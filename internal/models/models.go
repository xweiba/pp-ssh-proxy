package models

import "time"

// Server represents an SSH server configuration.
type Server struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Host          string    `json:"host"`
	Port          int       `json:"port"`
	User          string    `json:"user"`
	AuthMethod    string    `json:"authMethod"`              // "password" | "key" | "agent"
	Password      string    `json:"password,omitempty"`
	KeyPath       string    `json:"keyPath,omitempty"`       // Path to private key file
	KeyContent    string    `json:"keyContent,omitempty"`    // Inline private key content
	Passphrase    string    `json:"passphrase,omitempty"`    // Key passphrase
	StrictHostKey bool      `json:"strictHostKey"`           // Verify host key
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

// ProxyType represents the type of local proxy protocol.
type ProxyType string

const (
	ProxyTypeSOCKS5 ProxyType = "socks5"
	ProxyTypeSOCKS4 ProxyType = "socks4"
	ProxyTypeHTTP   ProxyType = "http"
)

// ProxyConfig represents a proxy configuration with a chain of SSH hops.
type ProxyConfig struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Type      ProxyType `json:"type"`      // "socks5" | "socks4" | "http"
	LocalPort int       `json:"localPort"` // Listen port
	Hops      []Hop     `json:"hops"`      // Ordered chain, at least 1
	// Proxy-level authentication (optional)
	AuthUser  string `json:"authUser,omitempty"`
	AuthPass  string `json:"authPass,omitempty"`
	LanAccess bool   `json:"lanAccess"` // Allow LAN access (bind 0.0.0.0 instead of 127.0.0.1)
	Enabled   bool   `json:"enabled"`   // Auto-start on app launch
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Hop represents one node in the proxy chain, referencing a Server by ID.
type Hop struct {
	ServerID string `json:"serverId"`
}

// ProxyStatus represents the current state of a running proxy.
type ProxyStatus struct {
	ProxyID     string     `json:"proxyId"`
	Running     bool       `json:"running"`
	Type        ProxyType  `json:"type"`
	LocalPort   int        `json:"localPort"`
	ConnectedAt *time.Time `json:"connectedAt,omitempty"`
	BytesIn     int64      `json:"bytesIn"`
	BytesOut    int64      `json:"bytesOut"`
	ActiveConns int        `json:"activeConns"`
	Error       string     `json:"error,omitempty"`
}

// ConfigFile is the top-level structure of the config JSON file.
type ConfigFile struct {
	Servers   []Server      `json:"servers"`
	Proxies   []ProxyConfig `json:"proxies"`
	JWTSecret string        `json:"jwtSecret"` // Random secret for JWT signing
}
