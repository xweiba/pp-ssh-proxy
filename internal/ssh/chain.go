package ssh

import (
	"fmt"
	"net"
	"time"

	"ssh-proxy/internal/models"

	gossh "golang.org/x/crypto/ssh"
)

// Chain represents a sequence of SSH connections (multi-hop).
type Chain struct {
	clients []*gossh.Client
	configs []*models.Server
}

// BuildChain creates an SSH chain from a list of server configs.
// The first hop is dialed directly; each subsequent hop is dialed
// through the previous hop's SSH connection.
func BuildChain(servers []*models.Server) (*Chain, error) {
	if len(servers) == 0 {
		return nil, fmt.Errorf("at least one server required")
	}

	var clients []*gossh.Client

	// First hop: direct dial
	c1, err := NewClient(servers[0])
	if err != nil {
		return nil, fmt.Errorf("hop 0 (%s): %w", servers[0].Name, err)
	}
	clients = append(clients, c1)

	// Subsequent hops: dial through previous hop
	for i := 1; i < len(servers); i++ {
		prevClient := clients[i-1]
		server := servers[i]

		if server.Port == 0 {
			server.Port = 22
		}
		addr := fmt.Sprintf("%s:%d", server.Host, server.Port)

		// Dial through the previous SSH connection
		conn, err := prevClient.Dial("tcp", addr)
		if err != nil {
			// Close previous clients on failure
			for _, c := range clients {
				c.Close()
			}
			return nil, fmt.Errorf("hop %d (%s): dial through tunnel: %w", i, server.Name, err)
		}

		// Create SSH client over the tunneled connection
		authMethods, err := buildAuthMethods(server)
		if err != nil {
			conn.Close()
			for _, c := range clients {
				c.Close()
			}
			return nil, fmt.Errorf("hop %d (%s): auth: %w", i, server.Name, err)
		}

		sshConfig := &gossh.ClientConfig{
			User:            server.User,
			Auth:            authMethods,
			HostKeyCallback: gossh.InsecureIgnoreHostKey(),
			Timeout:         15 * time.Second,
		}

		c, chans, reqs, err := gossh.NewClientConn(conn, addr, sshConfig)
		if err != nil {
			conn.Close()
			for _, c := range clients {
				c.Close()
			}
			return nil, fmt.Errorf("hop %d (%s): ssh handshake: %w", i, server.Name, err)
		}

		clients = append(clients, gossh.NewClient(c, chans, reqs))
	}

	return &Chain{clients: clients, configs: servers}, nil
}

// Dial connects to the target address through the entire SSH chain.
// The connection goes through all hops and exits from the last server.
func (c *Chain) Dial(network, addr string) (net.Conn, error) {
	if len(c.clients) == 0 {
		return nil, fmt.Errorf("chain has no connections")
	}
	return c.clients[len(c.clients)-1].Dial(network, addr)
}

// Close closes all SSH connections in the chain, from last to first.
func (c *Chain) Close() error {
	var lastErr error
	for i := len(c.clients) - 1; i >= 0; i-- {
		if err := c.clients[i].Close(); err != nil {
			lastErr = err
		}
	}
	return lastErr
}

// IsAlive checks if the chain is still healthy by pinging the last client.
func (c *Chain) IsAlive() bool {
	if len(c.clients) == 0 {
		return false
	}
	_, _, err := c.clients[len(c.clients)-1].SendRequest("keepalive@openssh.com", true, nil)
	return err == nil
}

// Hops returns the number of hops in the chain.
func (c *Chain) Hops() int {
	return len(c.clients)
}
