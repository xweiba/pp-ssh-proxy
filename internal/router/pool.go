package router

import (
	"fmt"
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
	return net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", d.Port))
}
