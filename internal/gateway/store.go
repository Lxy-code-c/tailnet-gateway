package gateway

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type AuditEntry struct {
	At     string `json:"at"`
	Action string `json:"action"`
	Detail string `json:"detail"`
	Remote string `json:"remote"`
	OK     bool   `json:"ok"`
}

type AuditLog struct {
	mu   sync.Mutex
	path string
	last []AuditEntry
}

func NewAuditLog(path string) *AuditLog {
	l := &AuditLog{path: path}
	if b, err := os.ReadFile(path); err == nil {
		for _, line := range splitLines(b) {
			var e AuditEntry
			if json.Unmarshal([]byte(line), &e) == nil {
				l.last = append(l.last, e)
			}
		}
		if len(l.last) > 200 {
			l.last = l.last[len(l.last)-200:]
		}
	}
	return l
}

func splitLines(b []byte) []string {
	var out []string
	start := 0
	for i, c := range b {
		if c == '\n' {
			if i > start {
				out = append(out, string(b[start:i]))
			}
			start = i + 1
		}
	}
	if start < len(b) {
		out = append(out, string(b[start:]))
	}
	return out
}

func (l *AuditLog) Add(action, detail, remote string, ok bool) {
	e := AuditEntry{At: time.Now().Format(time.RFC3339), Action: action, Detail: detail, Remote: remote, OK: ok}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.last = append(l.last, e)
	if len(l.last) > 200 {
		l.last = l.last[len(l.last)-200:]
	}
	_ = os.MkdirAll(filepath.Dir(l.path), 0o700)
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	b, _ := json.Marshal(e)
	_, _ = f.Write(append(b, '\n'))
}

func (l *AuditLog) Recent(n int) []AuditEntry {
	l.mu.Lock()
	defer l.mu.Unlock()
	if n <= 0 || n > len(l.last) {
		n = len(l.last)
	}
	out := make([]AuditEntry, n)
	copy(out, l.last[len(l.last)-n:])
	return out
}
