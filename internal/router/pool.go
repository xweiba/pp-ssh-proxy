package router

import (
	"errors"
	"fmt"
	"net"
	"time"
)

type Pool struct{ nodes []PoolNode }

type PoolNode struct {
	ID       string
	Name     string
	Protocol string
	Dialer   Dialer
}

type Dialer interface {
	Dial(network, addr string) (net.Conn, error)
}

func NewPool() *Pool { return &Pool{} }

func (p *Pool) Add(node PoolNode) {
	for i := range p.nodes {
		if p.nodes[i].ID == node.ID {
			p.nodes[i] = node
			return
		}
	}
	p.nodes = append(p.nodes, node)
}

func (p *Pool) Remove(id string) {
	for i := range p.nodes {
		if p.nodes[i].ID == id {
			p.nodes = append(p.nodes[:i], p.nodes[i+1:]...)
			return
		}
	}
}

func (p *Pool) Get(id string) *PoolNode {
	for i := range p.nodes {
		if p.nodes[i].ID == id {
			return &p.nodes[i]
		}
	}
	return nil
}

func (p *Pool) All() []PoolNode { return p.nodes }
func (p *Pool) Count() int      { return len(p.nodes) }

// Close closes any node dialers that hold embedded resources.
func (p *Pool) Close() error {
	var err error
	for _, node := range p.nodes {
		if closer, ok := node.Dialer.(interface{ Close() error }); ok {
			err = errors.Join(err, closer.Close())
		}
	}
	return err
}

type DirectDialer struct{}

func (d *DirectDialer) Dial(network, addr string) (net.Conn, error) {
	return net.DialTimeout(network, addr, 10*time.Second)
}

// UnsupportedDialer is used where old code used fake direct-dial implementations.
// It deliberately fails instead of pretending a protocol is supported.
type UnsupportedDialer struct {
	Protocol string
	Reason   string
}

func (d *UnsupportedDialer) Dial(network, addr string) (net.Conn, error) {
	reason := d.Reason
	if reason == "" {
		reason = "embedded protocol engine is not implemented for this protocol/variant"
	}
	return nil, fmt.Errorf("protocol %s unsupported: %s", d.Protocol, reason)
}
