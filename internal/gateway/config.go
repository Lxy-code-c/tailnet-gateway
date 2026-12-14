package gateway

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
)

type WoLTarget struct {
	Name      string `json:"name"`
	MAC       string `json:"mac"`
	Broadcast string `json:"broadcast"`
	Password  string `json:"password,omitempty"`
}

type ConnectTarget struct {
	Name     string `json:"name"`
	Protocol string `json:"protocol"` // rdp | vnc | ssh
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username,omitempty"`
}

type Config struct {
	Token         string          `json:"-"`
	Listen        string          `json:"listen"`
	TsnetHostname string          `json:"tsnetHostname"`
	StateDir      string          `json:"stateDir"`
	AllowedRoots  []string        `json:"allowedRoots"`
	WoL           []WoLTarget     `json:"wol"`
	Connect       []ConnectTarget `json:"connect"`
}

func LoadConfig(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	if c.TsnetHostname == "" {
		c.TsnetHostname = "tngateway"
	}
	if c.StateDir == "" {
		c.StateDir = "data/tsnet"
	}
	for i := range c.AllowedRoots {
		p, err := filepath.Abs(c.AllowedRoots[i])
		if err != nil {
			return nil, fmt.Errorf("allowedRoots[%d]: %w", i, err)
		}
		c.AllowedRoots[i] = p
	}
	for i := range c.WoL {
		m := c.WoL[i]
		if m.Name == "" {
			return nil, fmt.Errorf("wol[%d]: name 不能为空", i)
		}
		if _, err := net.ParseMAC(m.MAC); err != nil {
			return nil, fmt.Errorf("wol[%d] %s: MAC 无效: %w", i, m.Name, err)
		}
		if m.Broadcast == "" {
			c.WoL[i].Broadcast = "255.255.255.255"
		}
		if ip := net.ParseIP(c.WoL[i].Broadcast); ip == nil {
			return nil, fmt.Errorf("wol[%d] %s: broadcast 不是 IP", i, m.Name)
		}
	}
	for i := range c.Connect {
		t := c.Connect[i]
		if t.Name == "" || t.Host == "" {
			return nil, fmt.Errorf("connect[%d]: name/host 不能为空", i)
		}
		switch strings.ToLower(t.Protocol) {
		case "rdp", "vnc", "ssh":
		default:
			return nil, fmt.Errorf("connect[%d] %s: protocol 必须是 rdp/vnc/ssh", i, t.Name)
		}
		if t.Port == 0 {
			switch strings.ToLower(t.Protocol) {
			case "rdp":
				c.Connect[i].Port = 3389
			case "vnc":
				c.Connect[i].Port = 5900
			case "ssh":
				c.Connect[i].Port = 22
			}
		}
	}
	if len(c.AllowedRoots) == 0 {
		return nil, errors.New("allowedRoots 不能为空：不配置根目录就只能看状态，不能读文件")
	}
	return &c, nil
}
