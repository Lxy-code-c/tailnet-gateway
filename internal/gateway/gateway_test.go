package gateway

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testConfig(t *testing.T) *Config {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "docs", "a.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc/passwd", filepath.Join(dir, "escape")); err != nil {
		t.Fatal(err)
	}
	return &Config{Token: "0123456789abcdef", AllowedRoots: []string{dir}, TsnetHostname: "test",
		WoL:     []WoLTarget{{Name: "nas", MAC: "aa:bb:cc:dd:ee:ff", Broadcast: "192.168.1.255"}},
		Connect: []ConnectTarget{{Name: "pc", Protocol: "rdp", Host: "100.64.0.2", Port: 3389, Username: "u"}}}
}

func newTestServer(t *testing.T) (*Server, *Config) {
	cfg := testConfig(t)
	return New(cfg, func() (string, []string, string) { return "gw", []string{"100.64.0.1"}, "ts.net" }), cfg
}

func TestConfigRejectsBadMACAndEmptyRoots(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "c.json")
	_ = os.WriteFile(p, []byte(`{"allowedRoots":["`+d+`"],"wol":[{"name":"x","mac":"nope"}]}`), 0o644)
	if _, err := LoadConfig(p); err == nil {
		t.Fatal("坏 MAC 应被拒绝")
	}
	_ = os.WriteFile(p, []byte(`{"allowedRoots":[]}`), 0o644)
	if _, err := LoadConfig(p); err == nil {
		t.Fatal("空根目录应被拒绝")
	}
}

func TestMagicPacket(t *testing.T) {
	mac, _ := net.ParseMAC("aa:bb:cc:dd:ee:ff")
	pkt, err := MagicPacket(mac, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(pkt) != 102 || !bytes.Equal(pkt[:6], []byte{255, 255, 255, 255, 255, 255}) {
		t.Fatalf("包长度/头不对: %d", len(pkt))
	}
	for i := 0; i < 16; i++ {
		if !bytes.Equal(pkt[6+i*6:12+i*6], mac) {
			t.Fatal("MAC 重复段不对")
		}
	}
	if _, err := MagicPacket(net.HardwareAddr{1, 2, 3}, ""); err == nil {
		t.Fatal("短 MAC 应拒绝")
	}
}

func TestSafeJoinBlocksTraversalAndSymlink(t *testing.T) {
	cfg := testConfig(t)
	if _, err := safeJoin(cfg.AllowedRoots[0], "../etc/passwd"); err == nil {
		t.Fatal(".. 应被拒绝")
	}
	if _, err := safeJoin(cfg.AllowedRoots[0], "/etc/passwd"); err == nil {
		t.Fatal("绝对路径应被拒绝")
	}
	if _, err := safeJoin(cfg.AllowedRoots[0], "escape"); err == nil {
		t.Fatal("符号链接应被拒绝")
	}
	full, err := safeJoin(cfg.AllowedRoots[0], "docs/a.txt")
	if err != nil || !strings.HasSuffix(full, "a.txt") {
		t.Fatalf("正常路径失败: %v", err)
	}
}

func TestAuthAndAPI(t *testing.T) {
	s, cfg := newTestServer(t)
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	res, _ := http.Get(ts.URL + "/api/info")
	if res.StatusCode != 401 {
		t.Fatalf("未登录应 401，得到 %d", res.StatusCode)
	}

	form := url.Values{"token": {cfg.Token}}
	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, _ = noRedirect.PostForm(ts.URL+"/login", form)
	if res.StatusCode != 303 {
		t.Fatalf("登录应跳转，得到 %d", res.StatusCode)
	}
	var cookie *http.Cookie
	for _, c := range res.Cookies() {
		if c.Name == cookieName {
			cookie = c
		}
	}
	if cookie == nil || cookie.Value == "" {
		t.Fatal("没有会话 cookie")
	}

	req, _ := http.NewRequest("GET", ts.URL+"/api/info", nil)
	req.AddCookie(cookie)
	res, _ = http.DefaultClient.Do(req)
	var info map[string]any
	_ = json.NewDecoder(res.Body).Decode(&info)
	if res.StatusCode != 200 {
		t.Fatalf("带 cookie 应 200，得到 %d", res.StatusCode)
	}
	wb, _ := json.Marshal(info["wol"])
	if strings.Contains(string(wb), "password") {
		t.Fatal("WoL 密码不应回显")
	}

	// 文件列表
	req, _ = http.NewRequest("GET", ts.URL+"/api/files?root=0&path=docs", nil)
	req.AddCookie(cookie)
	res, _ = http.DefaultClient.Do(req)
	var fl map[string]any
	_ = json.NewDecoder(res.Body).Decode(&fl)
	if res.StatusCode != 200 {
		t.Fatalf("文件列表失败 %d", res.StatusCode)
	}

	// 路径穿越
	req, _ = http.NewRequest("GET", ts.URL+"/api/files?root=0&path=../etc/passwd", nil)
	req.AddCookie(cookie)
	res, _ = http.DefaultClient.Do(req)
	if res.StatusCode != 403 {
		t.Fatalf("穿越应 403，得到 %d", res.StatusCode)
	}

	// WoL 白名单
	body := strings.NewReader(`{"name":"不存在"}`)
	req, _ = http.NewRequest("POST", ts.URL+"/api/wol", body)
	req.AddCookie(cookie)
	req.Header.Set("content-type", "application/json")
	res, _ = http.DefaultClient.Do(req)
	if res.StatusCode != 404 {
		t.Fatalf("未知 WoL 目标应 404，得到 %d", res.StatusCode)
	}
}
