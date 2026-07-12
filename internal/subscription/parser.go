package subscription

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"ssh-proxy/internal/models"

	"gopkg.in/yaml.v3"
)

// Node represents a parsed proxy node from any subscription format.
type Node struct {
	Name           string   `json:"name"`
	Type           string   `json:"type"` // ss, ssr, vmess, vless, trojan, http, socks5
	Server         string   `json:"host"`
	Port           int      `json:"port"`
	User           string   `json:"user,omitempty"`
	Password       string   `json:"password,omitempty"`
	Method         string   `json:"method,omitempty"`  // encryption method for SS/SSR
	UUID           string   `json:"uuid,omitempty"`    // for VMess/VLESS
	AlterID        int      `json:"alterId,omitempty"` // for VMess
	Network        string   `json:"network,omitempty"` // ws, tcp, grpc
	Path           string   `json:"path,omitempty"`    // ws path
	Flow           string   `json:"flow,omitempty"`
	Security       string   `json:"security,omitempty"`
	Fingerprint    string   `json:"fingerprint,omitempty"`
	ALPN           []string `json:"alpn,omitempty"`
	Host           string   `json:"hostHeader,omitempty"`
	ServiceName    string   `json:"serviceName,omitempty"`
	Mode           string   `json:"mode,omitempty"`
	Obfs           string   `json:"obfs,omitempty"`
	ObfsPassword   string   `json:"obfsPassword,omitempty"`
	UpMbps         int      `json:"upMbps,omitempty"`
	DownMbps       int      `json:"downMbps,omitempty"`
	RealityPubKey  string   `json:"realityPubKey,omitempty"`
	RealityShortID string   `json:"realityShortId,omitempty"`
	TLS            bool     `json:"tls,omitempty"`
	SkipCert       bool     `json:"skipCertVerify,omitempty"`
}

var httpClient = &http.Client{Timeout: 90 * time.Second}

// FetchURL downloads and parses a subscription URL.
func FetchURL(rawURL string) ([]*models.Server, error) {
	resp, err := httpClient.Get(rawURL)
	if err != nil {
		return nil, fmt.Errorf("fetch URL: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 10*1024*1024)) // 10MB limit
	if err != nil {
		return nil, fmt.Errorf("read body: %w", err)
	}

	return Parse(string(body))
}

// Parse detects format and parses subscription content.
func Parse(raw string) ([]*models.Server, error) {
	raw = strings.TrimSpace(raw)

	// 1. Try base64 decode
	if !strings.HasPrefix(raw, "{") && !strings.HasPrefix(raw, "proxies") && !strings.HasPrefix(raw, "ss://") && !strings.HasPrefix(raw, "vmess://") && !strings.HasPrefix(raw, "trojan://") && !strings.HasPrefix(raw, "vless://") && !strings.HasPrefix(raw, "ssr://") {
		decoded, err := tryBase64(raw)
		if err == nil && len(decoded) > 10 {
			servers, err := Parse(decoded)
			if err == nil && len(servers) > 0 {
				return servers, nil
			}
		}
	}

	// 2. Try Clash YAML
	var clashConfig struct {
		Proxies []yaml.Node `yaml:"proxies"`
	}
	if err := yaml.Unmarshal([]byte(raw), &clashConfig); err == nil && len(clashConfig.Proxies) > 0 {
		return parseClashProxies(clashConfig.Proxies), nil
	}

	// 3. Try per-line format (ss://, vmess://, trojan://, etc.)
	lines := strings.Split(raw, "\n")
	var nodes []Node
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		node := parseSingleLink(line)
		if node != nil {
			nodes = append(nodes, *node)
		}
	}
	if len(nodes) > 0 {
		return nodesToServers(nodes), nil
	}

	return nil, fmt.Errorf("无法识别的订阅格式")
}

func parseSingleLink(link string) *Node {
	link = strings.TrimSpace(link)
	switch {
	case strings.HasPrefix(link, "ss://"):
		return parseSSLink(link)
	case strings.HasPrefix(link, "ssr://"):
		return parseSSRLink(link)
	case strings.HasPrefix(link, "vmess://"):
		return parseVMessLink(link)
	case strings.HasPrefix(link, "vless://"):
		return parseVLESSLink(link)
	case strings.HasPrefix(link, "trojan://"):
		return parseTrojanLink(link)
	case strings.HasPrefix(link, "http://"), strings.HasPrefix(link, "https://"):
		return parseHTTPLink(link)
	case strings.HasPrefix(link, "socks5://"):
		return parseSocksLink(link)
	}
	return nil
}

func tryBase64(s string) (string, error) {
	// Try standard and URL-safe base64
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.URLEncoding, base64.RawStdEncoding, base64.RawURLEncoding} {
		decoded, err := enc.DecodeString(s)
		if err == nil && len(decoded) > 5 {
			return string(decoded), nil
		}
	}
	return "", fmt.Errorf("not base64")
}

// --- Clash YAML parsing ---

type clashProxy struct {
	Name        string            `yaml:"name"`
	Type        string            `yaml:"type"`
	Server      string            `yaml:"server"`
	Port        int               `yaml:"port"`
	Username    string            `yaml:"username"`
	Password    string            `yaml:"password"`
	UUID        string            `yaml:"uuid"`
	AlterID     int               `yaml:"alterId"`
	Cipher      string            `yaml:"cipher"`
	Method      string            `yaml:"method"`
	Network     string            `yaml:"network"`
	WSPath      string            `yaml:"ws-path"`
	WSHost      string            `yaml:"ws-headers"`
	WSOpts      map[string]any    `yaml:"ws-opts"`
	GrpcOpts    map[string]any    `yaml:"grpc-opts"`
	HTTPOpts    map[string]any    `yaml:"http-opts"`
	TLS         bool              `yaml:"tls"`
	SkipCert    bool              `yaml:"skip-cert-verify"`
	SNI         string            `yaml:"sni"`
	ServerName  string            `yaml:"servername"`
	Flow        string            `yaml:"flow"`
	Security    string            `yaml:"security"`
	Fingerprint string            `yaml:"client-fingerprint"`
	ALPN        []string          `yaml:"alpn"`
	RealityOpts map[string]string `yaml:"reality-opts"`
	Obfs        string            `yaml:"obfs"`
	ObfsPass    string            `yaml:"obfs-password"`
	Up          int               `yaml:"up"`
	Down        int               `yaml:"down"`
	UpMbps      int               `yaml:"upmbps"`
	DownMbps    int               `yaml:"downmbps"`
}

func parseClashProxies(nodes []yaml.Node) []*models.Server {
	var servers []*models.Server
	for _, n := range nodes {
		var cp clashProxy
		if err := n.Decode(&cp); err != nil {
			continue
		}
		if cp.Server == "" || cp.Port == 0 {
			continue
		}

		node := Node{
			Name:         cp.Name,
			Server:       cp.Server,
			Port:         cp.Port,
			Password:     cp.Password,
			UUID:         cp.UUID,
			AlterID:      cp.AlterID,
			Network:      cp.Network,
			Path:         firstNonEmpty(cp.WSPath, stringFromMap(cp.WSOpts, "path")),
			Host:         firstNonEmpty(cp.ServerName, cp.SNI, headerHost(cp.WSOpts)),
			ServiceName:  stringFromMap(cp.GrpcOpts, "grpc-service-name"),
			Mode:         stringFromMap(cp.GrpcOpts, "grpc-mode"),
			Security:     cp.Security,
			Fingerprint:  cp.Fingerprint,
			ALPN:         cp.ALPN,
			Obfs:         cp.Obfs,
			ObfsPassword: cp.ObfsPass,
			UpMbps:       firstNonZero(cp.UpMbps, cp.Up),
			DownMbps:     firstNonZero(cp.DownMbps, cp.Down),
			TLS:          cp.TLS || cp.Security == "tls" || cp.Security == "reality",
			SkipCert:     cp.SkipCert,
		}

		switch cp.Type {
		case "ss":
			node.Type = "ss"
			node.Method = cp.Cipher
			if node.Method == "" {
				node.Method = cp.Method
			}
			node.Password = cp.Password
		case "ssr":
			node.Type = "ssr"
			node.Method = cp.Cipher
			node.Password = cp.Password
		case "vmess":
			node.Type = "vmess"
			node.UUID = cp.UUID
			node.Password = cp.UUID
			node.AlterID = cp.AlterID
			node.Method = cp.Cipher
		case "vless":
			node.Type = "vless"
			node.Password = cp.UUID
			node.UUID = cp.UUID
			node.Flow = cp.Flow
			if cp.RealityOpts != nil {
				node.RealityPubKey = cp.RealityOpts["public-key"]
				node.RealityShortID = cp.RealityOpts["short-id"]
			}
		case "trojan":
			node.Type = "trojan"
			node.Password = cp.Password
		case "anytls":
			node.Type = "anytls"
			node.Password = cp.Password
		case "hysteria2", "hy2":
			node.Type = "hysteria2"
			node.Password = cp.Password
		case "http":
			node.Type = "http"
			node.User = cp.Username
			node.Password = cp.Password
		case "socks5":
			node.Type = "socks5"
			node.User = cp.Username
			node.Password = cp.Password
		default:
			continue
		}

		// Build a name if empty
		if node.Name == "" {
			node.Name = fmt.Sprintf("%s-%s:%d", cp.Type, cp.Server, cp.Port)
		}

		servers = append(servers, nodeToServer(node))
	}
	return servers
}

// --- Individual link parsers ---

// ss://BASE64(method:password)@host:port or ss://BASE64(method:password@host:port)
// SIP002: ss://BASE64(method:password@host:port?params)
func parseSSLink(link string) *Node {
	link = strings.TrimPrefix(link, "ss://")
	if idx := strings.Index(link, "#"); idx >= 0 {
		link = link[:idx]
	}

	// Try SIP002 format: method:password@host:port
	decoded, err := tryBase64(link)
	var userInfo, hostPort string
	if err == nil {
		rest := decoded
		if idx := strings.Index(rest, "@"); idx >= 0 {
			userInfo = rest[:idx]
			hostPort = rest[idx+1:]
		} else {
			userInfo = rest
			hostPort = ""
		}
	} else {
		// Plain format
		rest := link
		if idx := strings.Index(rest, "@"); idx >= 0 {
			userInfo = rest[:idx]
			hostPort = rest[idx+1:]
		}
	}

	parts := strings.SplitN(userInfo, ":", 2)
	method := parts[0]
	password := ""
	if len(parts) > 1 {
		password = parts[1]
	}

	host, port := splitHostPort(hostPort)
	if host == "" {
		return nil
	}

	return &Node{
		Type: "ss", Name: fmt.Sprintf("SS-%s", host),
		Server: host, Port: port, Method: method, Password: password,
	}
}

func parseSSRLink(link string) *Node {
	link = strings.TrimPrefix(link, "ssr://")
	decoded, err := tryBase64(link)
	if err != nil {
		return nil
	}
	// Format: host:port:protocol:method:obfs:base64pass/?params
	parts := strings.SplitN(decoded, "/?", 2)
	main := strings.Split(parts[0], ":")
	if len(main) < 6 {
		return nil
	}
	host := main[0]
	port := atoi(main[1])
	_ = main[2] // protocol
	method := main[3]
	// obfs := main[4]
	passB64 := main[5]
	password, _ := tryBase64(passB64)

	return &Node{
		Type: "ssr", Name: fmt.Sprintf("SSR-%s", host),
		Server: host, Port: port, Method: method, Password: password,
	}
}

// vmess://base64(json)
func parseVMessLink(link string) *Node {
	link = strings.TrimPrefix(link, "vmess://")
	decoded, err := tryBase64(link)
	if err != nil {
		return nil
	}
	var vm struct {
		Ps      string `json:"ps"`
		Add     string `json:"add"`
		Port    int    `json:"port,omitempty"`
		PortStr string `json:"port"`
		ID      string `json:"id"`
		Aid     int    `json:"aid,omitempty"`
		AidStr  string `json:"aid"`
		Net     string `json:"net"`
		Path    string `json:"path"`
		Host    string `json:"host"`
		TLS     string `json:"tls"`
	}
	if err := json.Unmarshal([]byte(decoded), &vm); err != nil {
		return nil
	}
	port := vm.Port
	if port == 0 && vm.PortStr != "" {
		fmt.Sscanf(vm.PortStr, "%d", &port)
	}
	aid := vm.Aid
	if aid == 0 && vm.AidStr != "" {
		fmt.Sscanf(vm.AidStr, "%d", &aid)
	}
	tls := vm.TLS == "tls" || vm.TLS == "1"

	return &Node{
		Type: "vmess", Name: or(vm.Ps, "VMess-"+vm.Add),
		Server: vm.Add, Port: port, UUID: vm.ID, Password: vm.ID, AlterID: aid,
		Network: vm.Net, Path: vm.Path, Host: vm.Host, TLS: tls, Security: vm.TLS,
	}
}

func parseVLESSLink(link string) *Node {
	link = strings.TrimPrefix(link, "vless://")
	// vless://uuid@host:port?params#name
	u, err := url.Parse(link)
	if err != nil {
		return nil
	}
	uuid := u.User.Username()
	host := u.Hostname()
	port := portFromStr(u.Port())
	name := u.Fragment

	params := u.Query()
	security := params.Get("security")
	return &Node{
		Type: "vless", Name: or(name, "VLESS-"+host),
		Server: host, Port: port, UUID: uuid, Password: uuid,
		Network: params.Get("type"), Path: params.Get("path"),
		Host: firstNonEmpty(params.Get("sni"), params.Get("host")), TLS: security == "tls" || security == "reality",
		Security: security, Flow: params.Get("flow"), Fingerprint: params.Get("fp"),
		ServiceName: params.Get("serviceName"), Mode: params.Get("mode"),
		RealityPubKey: params.Get("pbk"), RealityShortID: params.Get("sid"),
	}
}

func parseTrojanLink(link string) *Node {
	link = strings.TrimPrefix(link, "trojan://")
	// trojan://password@host:port?params#name
	u, err := url.Parse(link)
	if err != nil {
		return nil
	}
	password := u.User.Username()
	host := u.Hostname()
	port := portFromStr(u.Port())
	name := u.Fragment

	params := u.Query()
	return &Node{
		Type: "trojan", Name: or(name, "Trojan-"+host),
		Server: host, Port: port, Password: password,
		Network: params.Get("type"), Path: params.Get("path"),
		Host:     firstNonEmpty(params.Get("sni"), params.Get("host")),
		Security: params.Get("security"), ServiceName: params.Get("serviceName"), Mode: params.Get("mode"),
		TLS: true,
	}
}

func parseHTTPLink(link string) *Node {
	u, err := url.Parse(link)
	if err != nil {
		return nil
	}
	host := u.Hostname()
	port := portFromStr(u.Port())
	user, pass := "", ""
	if u.User != nil {
		user = u.User.Username()
		pass, _ = u.User.Password()
	}
	return &Node{
		Type: "http", Name: fmt.Sprintf("HTTP-%s", host),
		Server: host, Port: port, User: user, Password: pass,
	}
}

func parseSocksLink(link string) *Node {
	u, err := url.Parse(link)
	if err != nil {
		return nil
	}
	host := u.Hostname()
	port := portFromStr(u.Port())
	user, pass := "", ""
	if u.User != nil {
		user = u.User.Username()
		pass, _ = u.User.Password()
	}
	return &Node{
		Type: "socks5", Name: fmt.Sprintf("SOCKS5-%s", host),
		Server: host, Port: port, User: user, Password: pass,
	}
}

// --- Helpers ---

func splitHostPort(s string) (string, int) {
	if s == "" {
		return "", 0
	}
	// Handle IPv6 [::1]:port
	if strings.HasPrefix(s, "[") {
		if idx := strings.LastIndex(s, "]:"); idx >= 0 {
			return s[1:idx], portFromStr(s[idx+2:])
		}
		return s[1 : len(s)-1], 443
	}
	if idx := strings.LastIndex(s, ":"); idx >= 0 {
		return s[:idx], portFromStr(s[idx+1:])
	}
	return s, 443
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func firstNonZero(values ...int) int {
	for _, v := range values {
		if v != 0 {
			return v
		}
	}
	return 0
}

func stringFromMap(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, ok := m[key]
	if !ok {
		return ""
	}
	switch x := v.(type) {
	case string:
		return x
	case []any:
		if len(x) > 0 {
			if s, ok := x[0].(string); ok {
				return s
			}
		}
	}
	return fmt.Sprintf("%v", v)
}

func headerHost(wsOpts map[string]any) string {
	headers, ok := wsOpts["headers"].(map[string]any)
	if !ok {
		return ""
	}
	for _, k := range []string{"Host", "host"} {
		if v, ok := headers[k]; ok {
			return fmt.Sprintf("%v", v)
		}
	}
	return ""
}

func portFromStr(s string) int {
	if s == "" {
		return 443
	}
	var p int
	fmt.Sscanf(s, "%d", &p)
	if p == 0 {
		return 443
	}
	return p
}

func atoi(s string) int {
	var n int
	fmt.Sscanf(s, "%d", &n)
	return n
}

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func nodeToServer(n Node) *models.Server {
	now := time.Now()
	return &models.Server{
		Name:           n.Name,
		Protocol:       n.Type,
		Host:           n.Server,
		Port:           n.Port,
		User:           n.User,
		Password:       n.Password,
		Method:         n.Method,
		Flow:           n.Flow,
		Security:       n.Security,
		Fingerprint:    n.Fingerprint,
		ALPN:           n.ALPN,
		Network:        n.Network,
		Path:           n.Path,
		HostHeader:     n.Host,
		ServiceName:    n.ServiceName,
		Mode:           n.Mode,
		Obfs:           n.Obfs,
		ObfsPassword:   n.ObfsPassword,
		UpMbps:         n.UpMbps,
		DownMbps:       n.DownMbps,
		TLS:            n.TLS,
		SkipCert:       n.SkipCert,
		RealityPubKey:  n.RealityPubKey,
		RealityShortID: n.RealityShortID,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
}

func nodesToServers(nodes []Node) []*models.Server {
	var servers []*models.Server
	for _, n := range nodes {
		servers = append(servers, nodeToServer(n))
	}
	return servers
}

func orString(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
