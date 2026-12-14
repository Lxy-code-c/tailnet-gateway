package gateway

import (
	"embed"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

//go:embed web/*
var webFS embed.FS

type StatusFunc func() (hostname string, ips []string, tailnet string)

type Server struct {
	cfg     *Config
	audit   *AuditLog
	status  StatusFunc
	limiter *loginLimiter
}

func New(cfg *Config, status StatusFunc) *Server {
	return &Server{cfg: cfg, audit: NewAuditLog("data/audit.jsonl"), status: status, limiter: &loginLimiter{fails: map[string][]time.Time{}}}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("content-type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	mux.HandleFunc("/login", s.handleLogin)
	mux.HandleFunc("/styles.css", s.handleAsset("web/styles.css", "text/css; charset=utf-8"))
	mux.HandleFunc("/app.js", s.handleAsset("web/app.js", "text/javascript; charset=utf-8"))
	mux.Handle("/", s.requireAuth(s.handleIndex))
	mux.Handle("/api/info", s.requireAuth(s.handleInfo))
	mux.Handle("/api/audit", s.requireAuth(s.handleAudit))
	mux.Handle("/api/wol", s.requireAuth(s.handleWoL))
	mux.Handle("/api/files", s.requireAuth(s.handleFiles))
	mux.Handle("/api/connect/", s.requireAuth(s.handleConnect))
	return securityHeaders(mux)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("x-content-type-options", "nosniff")
		w.Header().Set("x-frame-options", "DENY")
		w.Header().Set("referrer-policy", "no-referrer")
		w.Header().Set("content-security-policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleAsset(name, ctype string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		b, err := webFS.ReadFile(name)
		if err != nil {
			httpError(w, 404, "asset missing")
			return
		}
		w.Header().Set("content-type", ctype)
		w.Header().Set("cache-control", "no-cache")
		_, _ = w.Write(b)
	}
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	b, err := webFS.ReadFile("web/index.html")
	if err != nil {
		httpError(w, 500, "页面缺失")
		return
	}
	w.Header().Set("content-type", "text/html; charset=utf-8")
	_, _ = w.Write(b)
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		b, _ := webFS.ReadFile("web/login.html")
		w.Header().Set("content-type", "text/html; charset=utf-8")
		_, _ = w.Write(b)
		return
	}
	if r.Method != http.MethodPost {
		httpError(w, 405, "method not allowed")
		return
	}
	ip := clientIP(r)
	if !s.limiter.allowed(ip) {
		s.audit.Add("login", "rate limited", ip, false)
		httpError(w, 429, "尝试过多，请 15 分钟后再试")
		return
	}
	_ = r.ParseForm()
	got := r.FormValue("token")
	if got == "" || subtleCompare(got, s.cfg.Token) == false {
		s.limiter.fail(ip)
		s.audit.Add("login", "bad token", ip, false)
		http.Redirect(w, r, "/login?bad=1", http.StatusSeeOther)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: tokenHash(s.cfg.Token), Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: r.TLS != nil, MaxAge: 12 * 3600})
	s.audit.Add("login", "ok", ip, true)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) handleInfo(w http.ResponseWriter, r *http.Request) {
	host, ips, tailnet := s.status()
	roots := make([]string, 0, len(s.cfg.AllowedRoots))
	for i, root := range s.cfg.AllowedRoots {
		roots = append(roots, fmt.Sprintf("%d: %s", i, root))
	}
	// WoL 的 secure password 不能回显给前端。
	wol := make([]WoLTarget, len(s.cfg.WoL))
	for i, t := range s.cfg.WoL {
		t.Password = ""
		wol[i] = t
	}
	writeJSON(w, map[string]any{
		"hostname": host, "ips": ips, "tailnet": tailnet, "roots": roots,
		"wol": wol, "connect": s.cfg.Connect,
		"limits": map[string]string{"fileMaxMB": "20", "portScan": "不做端口扫描"},
	})
}

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"entries": s.audit.Recent(60)})
}

func (s *Server) handleWoL(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.Header.Get("content-type") != "application/json" {
		httpError(w, 405, "只接受 JSON POST")
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		httpError(w, 400, "JSON 无效")
		return
	}
	var target *WoLTarget
	for i := range s.cfg.WoL {
		if s.cfg.WoL[i].Name == req.Name {
			target = &s.cfg.WoL[i]
		}
	}
	if target == nil {
		s.audit.Add("wol", req.Name, clientIP(r), false)
		httpError(w, 404, "没有这台允许唤醒的设备")
		return
	}
	if err := SendWoL(*target); err != nil {
		s.audit.Add("wol", req.Name, clientIP(r), false)
		httpError(w, 500, "发送失败："+err.Error())
		return
	}
	s.audit.Add("wol", target.Name+" ("+target.MAC+")", clientIP(r), true)
	writeJSON(w, map[string]any{"ok": true, "target": target.Name})
}

func (s *Server) handleConnect(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/api/connect/")
	var target *ConnectTarget
	for i := range s.cfg.Connect {
		if s.cfg.Connect[i].Name == name {
			target = &s.cfg.Connect[i]
		}
	}
	if target == nil {
		httpError(w, 404, "没有这个连接目标")
		return
	}
	switch strings.ToLower(target.Protocol) {
	case "rdp":
		body := fmt.Sprintf("full address:s:%s:%d\r\nusername:s:%s\r\nprompt for credentials:i:1\r\nauthentication level:i:2\r\n", target.Host, target.Port, target.Username)
		w.Header().Set("content-type", "application/x-rdp")
		w.Header().Set("content-disposition", `attachment; filename="`+target.Name+`.rdp"`)
		_, _ = w.Write([]byte(body))
	case "vnc":
		writeJSON(w, map[string]any{"uri": fmt.Sprintf("vnc://%s:%d", target.Host, target.Port), "hint": "用 VNC 客户端打开；密码请在目标机查看，网关不保存"})
	case "ssh":
		user := ""
		if target.Username != "" {
			user = target.Username + "@"
		}
		writeJSON(w, map[string]any{"command": fmt.Sprintf("ssh -p %d %s%s", target.Port, user, target.Host), "hint": "只生成命令，不代执行"})
	}
	s.audit.Add("connect", target.Name, clientIP(r), true)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("content-type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}

func httpError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("content-type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func subtleCompare(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	var v byte
	for i := range a {
		v |= a[i] ^ b[i]
	}
	return v == 0
}

func fmtSscan(s string, i *int) (int, error) { return strconv.Atoi(s) }

type TSListener interface {
	ListenTLS(network, addr string) (net.Listener, error)
}

func (s *Server) Run(tsnetMode bool, ts TSListener) error {
	handler := s.Handler()
	var ln net.Listener
	var err error
	if tsnetMode {
		ln, err = ts.ListenTLS("tcp", ":443")
	} else {
		ln, err = net.Listen("tcp", s.cfg.Listen)
	}
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 60 * time.Second}
	log.Printf("tngateway listening on %s (tsnet=%v)", ln.Addr(), tsnetMode)
	return srv.Serve(ln)
}
