package gateway

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type fileEntry struct {
	Name  string `json:"name"`
	Dir   bool   `json:"dir"`
	Size  int64  `json:"size"`
	MTime string `json:"mtime"`
}

func safeJoin(root, rel string) (string, error) {
	if strings.ContainsRune(rel, 0) {
		return "", errors.New("路径无效")
	}
	rel = filepath.FromSlash(rel)
	if filepath.IsAbs(rel) {
		return "", errors.New("不允许绝对路径")
	}
	clean := filepath.Clean(rel)
	if clean == "." {
		clean = ""
	}
	full := filepath.Join(root, clean)
	rootEval, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	// 逐段拒绝符号链接，避免从允许目录跳到别处。
	cur := root
	for _, part := range strings.Split(filepath.ToSlash(clean), "/") {
		if part == "" || part == "." {
			continue
		}
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("不允许跟随符号链接")
		}
	}
	eval, err := filepath.EvalSymlinks(full)
	if err != nil {
		return "", err
	}
	if eval != rootEval && !strings.HasPrefix(eval, rootEval+string(os.PathSeparator)) {
		return "", errors.New("路径越界")
	}
	return eval, nil
}

func (s *Server) handleFiles(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		httpError(w, 405, "method not allowed")
		return
	}
	rootIdx := r.URL.Query().Get("root")
	var root string
	if rootIdx == "" {
		root = s.cfg.AllowedRoots[0]
	} else {
		var i int
		if _, err := fmtSscan(rootIdx, &i); err != nil || i < 0 || i >= len(s.cfg.AllowedRoots) {
			httpError(w, 400, "root 无效")
			return
		}
		root = s.cfg.AllowedRoots[i]
	}
	rel := r.URL.Query().Get("path")
	full, err := safeJoin(root, rel)
	if err != nil {
		s.audit.Add("files", rel, clientIP(r), false)
		httpError(w, 403, err.Error())
		return
	}
	info, err := os.Stat(full)
	if err != nil {
		httpError(w, 404, "文件不存在")
		return
	}
	if info.IsDir() {
		entries, err := os.ReadDir(full)
		if err != nil {
			httpError(w, 403, "无法读取目录")
			return
		}
		out := make([]fileEntry, 0, len(entries))
		for _, e := range entries {
			if len(out) >= 500 {
				break
			}
			fi, err := e.Info()
			if err != nil {
				continue
			}
			out = append(out, fileEntry{Name: e.Name(), Dir: e.IsDir(), Size: fi.Size(), MTime: fi.ModTime().Format("2006-01-02 15:04")})
		}
		sort.Slice(out, func(i, j int) bool {
			if out[i].Dir != out[j].Dir {
				return out[i].Dir
			}
			return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
		})
		w.Header().Set("content-type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(map[string]any{"root": rootIdx, "path": rel, "entries": out})
		s.audit.Add("files", "list "+rel, clientIP(r), true)
		return
	}
	if info.Size() > 20<<20 {
		httpError(w, 413, "单文件上限 20 MB，请在目标机上直接取大文件")
		return
	}
	f, err := os.Open(full)
	if err != nil {
		httpError(w, 403, "无法打开文件")
		return
	}
	defer f.Close()
	w.Header().Set("content-type", "application/octet-stream")
	w.Header().Set("content-disposition", `attachment; filename="`+filepath.Base(full)+`"`)
	w.Header().Set("x-content-type-options", "nosniff")
	_, _ = io.Copy(w, f)
	s.audit.Add("files", "download "+rel, clientIP(r), true)
}
