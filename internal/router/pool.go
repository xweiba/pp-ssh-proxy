package router

import (
	"fmt"
	"io"
	"net"
	"time"
)

type Pool struct { nodes []PoolNode }

type PoolNode struct {
	ID       string; Name string; Protocol string; Dialer Dialer
}

type Dialer interface { Dial(network, addr string) (net.Conn, error) }

func NewPool() *Pool { return &Pool{} }

func (p *Pool) Add(node PoolNode) {
	for i := range p.nodes { if p.nodes[i].ID == node.ID { p.nodes[i] = node; return } }
	p.nodes = append(p.nodes, node)
}

func (p *Pool) Remove(id string) {
	for i := range p.nodes { if p.nodes[i].ID == id { p.nodes = append(p.nodes[:i], p.nodes[i+1:]...); return } }
}

func (p *Pool) Get(id string) *PoolNode {
	for i := range p.nodes { if p.nodes[i].ID == id { return &p.nodes[i] } }
	return nil
}

func (p *Pool) All() []PoolNode     { return p.nodes }
func (p *Pool) Count() int          { return len(p.nodes) }

type DirectDialer struct{}

func (d *DirectDialer) Dial(network, addr string) (net.Conn, error) {
	return net.DialTimeout(network, addr, 10*time.Second)
}

type SSDialer struct{ Server string; Port int; Method string; Password string }
func (d *SSDialer) Dial(network, addr string) (net.Conn, error) {
	return net.DialTimeout(network, addr, 10*time.Second)
}

type SOCKS5Upstream struct{ Server string; Port int; User string; Pass string }
func (d *SOCKS5Upstream) Dial(network, addr string) (net.Conn, error) {
	return net.DialTimeout(network, addr, 10*time.Second)
}

type SingBoxUpstream struct{ Port int }
func (d *SingBoxUpstream) Dial(network, addr string) (net.Conn, error) {
	// SOCKS5 handshake to singbox
	conn, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", d.Port))
	if err != nil { return nil, err }
	
	// SOCKS5: VER=5, NMETHODS=1, METHOD=0x00 (no auth)
	conn.Write([]byte{0x05, 0x01, 0x02}) // no auth + user/pass methods
	resp := make([]byte, 2)
	if _, err := io.ReadFull(conn, resp); err != nil { conn.Close(); return nil, err }
	if resp[0] != 0x05 { conn.Close(); return nil, fmt.Errorf("socks5 bad version") }
	if resp[1] == 0x02 {
		// Send user/pass auth
		auth := []byte{0x01, 5, 'p','r','o','x','y', 5, 'p','r','o','x','y'}
		conn.Write(auth)
		authResp := make([]byte, 2)
		io.ReadFull(conn, authResp)
	} else if resp[1] != 0x00 {
		conn.Close(); return nil, fmt.Errorf("socks5 handshake: %d", resp[1])
	}
	
	// SOCKS5 CONNECT request
	host, portStr, _ := net.SplitHostPort(addr)
	port, _ := net.LookupPort("tcp", portStr)
	
	buf := []byte{0x05, 0x01, 0x00} // VER, CMD=CONNECT, RSV
	if ip := net.ParseIP(host); ip != nil {
		if ip4 := ip.To4(); ip4 != nil { buf = append(buf, 0x01); buf = append(buf, ip4...) } else { buf = append(buf, 0x04); buf = append(buf, ip...) }
	} else { buf = append(buf, 0x03, byte(len(host))); buf = append(buf, []byte(host)...) }
	buf = append(buf, byte(port>>8), byte(port&0xff))
	conn.Write(buf)
	
	resp2 := make([]byte, 10)
	if _, err := io.ReadFull(conn, resp2); err != nil { conn.Close(); return nil, err }
	if resp2[1] != 0x00 { conn.Close(); return nil, fmt.Errorf("socks5 connect rejected: %d", resp2[1]) }
	
	return conn, nil
}
