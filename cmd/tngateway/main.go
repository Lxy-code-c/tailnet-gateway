package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"strings"
	"time"

	"github.com/Lxy-code-c/tailnet-gateway/internal/gateway"
	"tailscale.com/tsnet"
)

func main() {
	var (
		cfgPath = flag.String("config", "config.json", "配置文件路径")
		local   = flag.String("local", "", "本地调试监听地址，如 127.0.0.1:8443；不填则加入 tailnet")
		host    = flag.String("hostname", "", "覆盖配置里的 tsnet 主机名")
		state   = flag.String("state", "", "覆盖 tsnet 状态目录")
	)
	flag.Parse()

	cfg, err := gateway.LoadConfig(*cfgPath)
	if err != nil {
		log.Fatalf("配置错误：%v", err)
	}
	cfg.Token = os.Getenv("TNGATEWAY_TOKEN")
	if len(cfg.Token) < 16 {
		log.Fatal("必须设置 TNGATEWAY_TOKEN，至少 16 个字符；它决定谁能打开这个网关")
	}
	if *host != "" {
		cfg.TsnetHostname = *host
	}
	if *state != "" {
		cfg.StateDir = *state
	}

	if *local != "" {
		cfg.Listen = *local
		status := func() (string, []string, string) {
			var ips []string
			addrs, _ := net.InterfaceAddrs()
			for _, a := range addrs {
				if ipn, ok := a.(*net.IPNet); ok && !ipn.IP.IsLoopback() && !ipn.IP.IsLinkLocalUnicast() {
					ips = append(ips, ipn.IP.String())
				}
			}
			return cfg.TsnetHostname, ips, "local-debug"
		}
		srv := gateway.New(cfg, status)
		log.Printf("本地调试模式（不加入 tailnet），地址 %s", cfg.Listen)
		if err := srv.Run(false, nil); err != nil {
			log.Fatal(err)
		}
		return
	}

	ts := &tsnet.Server{
		Hostname: cfg.TsnetHostname,
		Dir:      cfg.StateDir,
		AuthKey:  os.Getenv("TS_AUTHKEY"),
		Logf:     log.Printf,
	}
	defer ts.Close()

	status := func() (string, []string, string) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		lc, err := ts.LocalClient()
		if err != nil {
			return cfg.TsnetHostname, nil, ""
		}
		st, err := lc.Status(ctx)
		if err != nil || st.Self == nil {
			return cfg.TsnetHostname, nil, ""
		}
		var ips []string
		for _, ip := range st.Self.TailscaleIPs {
			ips = append(ips, ip.String())
		}
		return st.Self.HostName, ips, st.MagicDNSSuffix
	}

	// 先监听会触发 tsnet 启动；没有 AuthKey 时会把登录 URL 打到日志。
	ln, err := ts.ListenTLS("tcp", ":443")
	if err != nil {
		log.Fatalf("tsnet 启动失败：%v（需要 TS_AUTHKEY 或先交互登录）", err)
	}
	hostname, ips, tailnet := status()
	log.Printf("已加入 tailnet：%s %s %s", hostname, strings.Join(ips, ","), tailnet)
	_ = ln.Close()

	srv := gateway.New(cfg, status)
	if err := srv.Run(true, ts); err != nil {
		log.Fatal(err)
	}
	fmt.Println("bye")
}
