package gateway

import (
	"encoding/hex"
	"fmt"
	"net"
	"strings"
	"time"
)

// MagicPacket builds a standard Wake-on-LAN magic packet.
func MagicPacket(mac net.HardwareAddr, password string) ([]byte, error) {
	if len(mac) != 6 {
		return nil, fmt.Errorf("MAC 必须是 6 字节")
	}
	pkt := make([]byte, 0, 102+6)
	for i := 0; i < 6; i++ {
		pkt = append(pkt, 0xFF)
	}
	for i := 0; i < 16; i++ {
		pkt = append(pkt, mac...)
	}
	if password != "" {
		pw := strings.ReplaceAll(password, ":", "")
		b, err := hex.DecodeString(pw)
		if err != nil || (len(b) != 4 && len(b) != 6) {
			return nil, fmt.Errorf("WoL 密码必须是 4 或 6 字节十六进制")
		}
		pkt = append(pkt, b...)
	}
	return pkt, nil
}

func SendWoL(t WoLTarget) error {
	mac, err := net.ParseMAC(t.MAC)
	if err != nil {
		return err
	}
	pkt, err := MagicPacket(mac, t.Password)
	if err != nil {
		return err
	}
	addr, err := net.ResolveUDPAddr("udp", net.JoinHostPort(t.Broadcast, "9"))
	if err != nil {
		return err
	}
	conn, err := net.DialUDP("udp", nil, addr)
	if err != nil {
		return err
	}
	defer conn.Close()
	for i := 0; i < 3; i++ {
		if _, err := conn.Write(pkt); err != nil {
			return err
		}
		time.Sleep(120 * time.Millisecond)
	}
	return nil
}
