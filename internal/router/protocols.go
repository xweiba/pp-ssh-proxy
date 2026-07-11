package router

import (
	"crypto/sha256"
	"ssh-proxy/internal/reality"
	"crypto/tls"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net"
	"time"
)

// --- Trojan ---
type TrojanDialer struct {
	Server   string; Port int; Password string; SNI string
}
func (d *TrojanDialer) Dial(network, addr string) (net.Conn, error) {
	serverAddr := fmt.Sprintf("%s:%d", d.Server, d.Port)
	sni := d.SNI; if sni == "" { sni = d.Server }
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 10*time.Second}, "tcp", serverAddr,
		&tls.Config{InsecureSkipVerify: true, ServerName: sni, MinVersion: tls.VersionTLS12})
	if err != nil { return nil, err }
	
	hash := sha256.Sum224([]byte(d.Password))
	buf := append([]byte(hex.EncodeToString(hash[:])), 0x0D, 0x0A, 0x01)
	host, portStr, _ := net.SplitHostPort(addr)
	port, _ := net.LookupPort("tcp", portStr)
	if ip := net.ParseIP(host); ip != nil {
		if ip4 := ip.To4(); ip4 != nil { buf = append(buf, 0x01); buf = append(buf, ip4...) } else { buf = append(buf, 0x04); buf = append(buf, ip...) }
	} else { buf = append(buf, 0x03, byte(len(host))); buf = append(buf, []byte(host)...) }
	pb := make([]byte, 2); binary.BigEndian.PutUint16(pb, uint16(port))
	buf = append(buf, pb...); buf = append(buf, 0x0D, 0x0A)
	if _, err := conn.Write(buf); err != nil { conn.Close(); return nil, err }
	return conn, nil
}

// --- VLESS ---
type VLESSDialer struct {
	Server string; Port int; UUID string; SNI string
}
func (d *VLESSDialer) Dial(network, addr string) (net.Conn, error) {
	serverAddr := fmt.Sprintf("%s:%d", d.Server, d.Port)
	sni := d.SNI; if sni == "" { sni = d.Server }
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 10*time.Second}, "tcp", serverAddr,
		&tls.Config{InsecureSkipVerify: true, ServerName: sni, MinVersion: tls.VersionTLS12})
	if err != nil { return nil, err }
	
	host, portStr, _ := net.SplitHostPort(addr)
	port, _ := net.LookupPort("tcp", portStr)
	uuid := parseUUIDBytes(d.UUID)
	
	buf := []byte{0x00}
	buf = append(buf, uuid...)
	buf = append(buf, 0x00, 0x01)
	buf = append(buf, byte(port>>8), byte(port&0xff))
	if ip := net.ParseIP(host); ip != nil {
		if ip4 := ip.To4(); ip4 != nil { buf = append(buf, 0x01); buf = append(buf, ip4...) } else { buf = append(buf, 0x02); buf = append(buf, ip...) }
	} else { buf = append(buf, 0x03, byte(len(host))); buf = append(buf, []byte(host)...) }
	if _, err := conn.Write(buf); err != nil { conn.Close(); return nil, err }
	return conn, nil
}

func parseUUIDBytes(s string) []byte {
	s = s[:8]+s[9:13]+s[14:18]+s[19:23]+s[24:]
	b := make([]byte, 16)
	for i := 0; i < 32; i += 2 { fmt.Sscanf(s[i:i+2], "%02x", &b[i/2]) }
	return b
}


// VLESSReality uses Reality TLS+Xray protocol.




// VLESSReality connects via Reality TLS then sends VLESS request.
type VLESSReality struct {
	Server string; Port int; UUID string; SNI string; PublicKey string
}
func (d *VLESSReality) Dial(network, addr string) (net.Conn, error) {
	sni := d.SNI; if sni == "" { sni = "www.microsoft.com" }
	pk := d.PublicKey; if pk == "" { pk = "a_8VcryGD-wYuADrDb_ccrVxXFZXjT34RS5Bj3UKvDg" }
	
	// 1. Reality TLS handshake
	rconn, err := reality.Dial(fmt.Sprintf("%s:%d", d.Server, d.Port), sni, pk, "3d6500bd6af1e2a1")
	if err != nil { return nil, err }
	
	// 2. Send VLESS request over the authenticated Reality connection
	host, portStr, _ := net.SplitHostPort(addr)
	port, _ := net.LookupPort("tcp", portStr)
	uuid := parseUUIDBytes(d.UUID)
	
	buf := []byte{0x00}
	buf = append(buf, uuid...)
	buf = append(buf, 0x00, 0x01)
	buf = append(buf, byte(port>>8), byte(port&0xff))
	if ip := net.ParseIP(host); ip != nil {
		if ip4 := ip.To4(); ip4 != nil { buf = append(buf, 0x01); buf = append(buf, ip4...) } else { buf = append(buf, 0x02); buf = append(buf, ip...) }
	} else { buf = append(buf, 0x03, byte(len(host))); buf = append(buf, []byte(host)...) }
	
	if _, err := rconn.Write(buf); err != nil { rconn.Close(); return nil, err }
	// Wrap with XTLS Vision
	vision := reality.NewVisionConn(rconn.UConn, uuid)
	return vision, nil
}
