package models

import "time"

// Server represents a proxy node configuration (SSH, SS, VMess, Trojan, etc).
type Server struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Protocol       string    `json:"protocol"`   // "ssh" | "ss" | "vmess" | "trojan" | "http" | "socks5"
	Host           string    `json:"host"`
	Port           int       `json:"port"`
	User           string    `json:"user,omitempty"`
	AuthMethod     string    `json:"authMethod,omitempty"`
	Password       string    `json:"password,omitempty"`
	KeyPath        string    `json:"keyPath,omitempty"`
	KeyContent     string    `json:"keyContent,omitempty"`
	Passphrase     string    `json:"passphrase,omitempty"`
	Method         string    `json:"method,omitempty"`
	Network        string    `json:"network,omitempty"`
	Path           string    `json:"path,omitempty"`
	HostHeader     string    `json:"hostHeader,omitempty"`
	TLS            bool      `json:"tls"`
	SkipCert       bool      `json:"skipCertVerify"`
	SubscriptionID string   `json:"subscriptionId,omitempty"`
	ChainNodes      []string `json:"chainNodes,omitempty"`
	RealityPubKey   string   `json:"realityPubKey,omitempty"`
	RealityShortID  string   `json:"realityShortId,omitempty"` // for ssh-chain: ordered list of server IDs
	Stale           bool     `json:"stale"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

// Subscription represents a managed subscription feed.
type Subscription struct {
	ID              string    `json:"id"`              // MD5 of URL
	Name            string    `json:"name"`
	URL             string    `json:"url"`
	RefreshInterval int       `json:"refreshInterval"` // minutes, 0=manual
	LastFetched     time.Time `json:"lastFetched"`
	Enabled         bool      `json:"enabled"`
	NodeCount       int       `json:"nodeCount"`
	CreatedAt       time.Time `json:"createdAt"`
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
	Servers     []Server      `json:"servers"`
	Proxies     []ProxyConfig `json:"proxies"`
	SmartProxy  SmartProxyCfg `json:"smartProxy"`  // Built-in smart proxy
	WebPort     int           `json:"webPort"`     // Web UI listen port (default 8080)
	AuthEnabled  bool          `json:"authEnabled"`  // Require password
	BrowserOpen  bool          `json:"browserOpen"`  // Auto-open browser on start
	JWTSecret    string        `json:"jwtSecret"`
}

// SmartProxyCfg is the built-in smart proxy configuration.
type SmartProxyCfg struct {
	Enabled   bool   `json:"enabled"`
	Port      int    `json:"port"`      // default 1080
	Type      string `json:"type"`      // "socks5" | "http"
	LanAccess bool   `json:"lanAccess"`
	AuthUser  string `json:"authUser,omitempty"`
	AuthPass  string `json:"authPass,omitempty"`
}
