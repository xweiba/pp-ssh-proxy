package manager

import (
	"fmt"
	"log"
	"sync"
	"time"

	"ssh-proxy/internal/config"
	"ssh-proxy/internal/models"
	proxy "ssh-proxy/internal/proxy"
	"ssh-proxy/internal/router"
	"ssh-proxy/internal/singbox"
	sshclient "ssh-proxy/internal/ssh"
)

type RunningProxy struct {
	Config    models.ProxyConfig
	Chain     *sshclient.Chain
	Server    *proxy.Server
	StartedAt time.Time
}

// ProxyManager manages the lifecycle of all proxy instances.
type ProxyManager struct {
	mu      sync.RWMutex
	proxies map[string]*RunningProxy
}

// New creates a new ProxyManager.
func New() *ProxyManager {
	return &ProxyManager{
		proxies: make(map[string]*RunningProxy),
	}
}

// Start builds the SSH chain and starts the proxy server.
func (pm *ProxyManager) Start(proxyCfg *models.ProxyConfig, cfg *models.ConfigFile) error {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	if _, exists := pm.proxies[proxyCfg.ID]; exists {
		return fmt.Errorf("proxy %s is already running", proxyCfg.ID)
	}

	// Resolve server configs for hops (smart proxy can have 0 hops)
	servers := make([]*models.Server, 0, len(proxyCfg.Hops))
	for _, hop := range proxyCfg.Hops {
		s := config.GetServer(cfg, hop.ServerID)
		if s == nil {
			return fmt.Errorf("server %s not found", hop.ServerID)
		}
		servers = append(servers, s)
	}

	// Build singbox nodes
	var sbNodes []singbox.NodeConfig
	for _, s := range cfg.Servers {
		if s.Protocol != "ssh" && s.Protocol != "ssh-chain" && s.Host != "" {
			sbNodes = append(sbNodes, singbox.NodeConfig{
				Protocol: s.Protocol, Address: s.Host, Port: s.Port,
				UUID: s.Password, Password: s.Password, Flow: s.Method,
				SNI: s.HostHeader, Network: s.Network, Path: s.Path,
				RealityPubKey: s.RealityPubKey, RealityShortID: s.RealityShortID,
			})
		}
	}
	if err := singbox.Start(sbNodes); err != nil { log.Printf("[manager] singbox: %v", err) }

	// Build Smart Router with all available nodes
	smartRouter := router.NewSmartRouter()

	// 1. Always add Direct node
	smartRouter.AddNode("direct", "直连", "direct", &router.DirectDialer{})
	// SingBox fallback (only used when individual nodes all fail)
	smartRouter.AddNode("singbox", "代理池", "fallback", &router.SingBoxUpstream{Port: singbox.Port()})

	// 2. Add SSH chain (if configured with hops)
	if len(servers) > 0 {
		chain, err := sshclient.BuildChain(servers)
		if err != nil {
			return fmt.Errorf("build chain: %w", err)
		}
		chainID := proxyCfg.ID
		smartRouter.AddNode(chainID, "SSH: "+proxyCfg.Name, "ssh", chain)
	}

	// 3. Add all other nodes from config
	for _, s := range cfg.Servers {
		if s.Protocol == "ssh-chain" && len(s.ChainNodes) > 0 {
			chainServers := make([]*models.Server, 0, len(s.ChainNodes))
			for _, refID := range s.ChainNodes {
				ref := config.GetServer(cfg, refID)
				if ref != nil { chainServers = append(chainServers, ref) }
			}
			if len(chainServers) > 0 {
				chain, err := sshclient.BuildChain(chainServers)
				if err == nil {
					smartRouter.AddNode(s.ID, s.Name, "ssh-chain", chain)
				}
			}
		} else if s.Protocol != "ssh" {
			dlr := createDialerForServer(&s)
			if dlr != nil { smartRouter.AddNode(s.ID, s.Name, s.Protocol, dlr) }
		}
	}

	log.Printf("[manager] smart router: %d nodes in pool, %d overrides", smartRouter.Pool().Count(), 0)

	// Prepare proxy auth (optional)
	var auth *proxy.Auth
	if proxyCfg.AuthUser != "" {
		auth = &proxy.Auth{User: proxyCfg.AuthUser, Pass: proxyCfg.AuthPass}
	}

	protocol := string(proxyCfg.Type)
	if protocol == "" {
		protocol = "socks5"
	}

	bindHost := "127.0.0.1"
	if proxyCfg.LanAccess {
		bindHost = "0.0.0.0"
	}

	// Start proxy server with smart router as dialer
	srv := proxy.New(smartRouter, protocol, auth)
	if err := srv.Start(bindHost, proxyCfg.LocalPort); err != nil {
		return fmt.Errorf("start %s proxy: %w", protocol, err)
	}

	// Store the running proxy
	pm.proxies[proxyCfg.ID] = &RunningProxy{
		Config:    *proxyCfg,
		Chain:     nil,
		Server:    srv,
		StartedAt: time.Now(),
	}

	log.Printf("[manager] proxy %s (%s) started on port %d", proxyCfg.Name, protocol, proxyCfg.LocalPort)
	return nil
}

// createDialerForServer creates a protocol-specific dialer.
func createDialerForServer(s *models.Server) router.Dialer {
	switch s.Protocol {
	case "ss":
		return &router.SSDialer{Server: s.Host, Port: s.Port, Method: s.Method, Password: s.Password}
	case "trojan":
		return &router.TrojanDialer{Server: s.Host, Port: s.Port, Password: s.Password, SNI: s.HostHeader}
	case "socks5":
		return &router.SOCKS5Upstream{Server: s.Host, Port: s.Port, User: s.User, Pass: s.Password}
	case "http":
		return &router.SOCKS5Upstream{Server: s.Host, Port: s.Port, User: s.User, Pass: s.Password}
	case "vless":
		return &router.VLESSReality{Server: s.Host, Port: s.Port, UUID: s.Password, SNI: s.HostHeader, PublicKey: s.Method}
	case "vmess":
		return &router.TrojanDialer{Server: s.Host, Port: s.Port, Password: s.Password, SNI: s.HostHeader}
	default:
		return nil
	}
}

// Stop shuts down the proxy server and closes the SSH chain.
func (pm *ProxyManager) Stop(proxyID string) error {
	pm.mu.Lock()
	defer pm.mu.Unlock()

	rp, exists := pm.proxies[proxyID]
	if !exists {
		return fmt.Errorf("proxy %s is not running", proxyID)
	}

	rp.Server.Stop()
	if rp.Chain != nil {
		if rp.Chain != nil { rp.Chain.Close() }
	}
	delete(pm.proxies, proxyID)

	log.Printf("[manager] proxy stopped: %s", rp.Config.Name)
	return nil
}

// Status returns the current status of a proxy.
func (pm *ProxyManager) Status(proxyID string) models.ProxyStatus {
	pm.mu.RLock()
	defer pm.mu.RUnlock()

	rp, exists := pm.proxies[proxyID]
	if !exists {
		return models.ProxyStatus{
			ProxyID: proxyID,
			Running: false,
		}
	}

	bytesIn, bytesOut, activeConns := rp.Server.Stats()

	return models.ProxyStatus{
		ProxyID:     proxyID,
		Running:     true,
		Type:        models.ProxyType(rp.Server.Protocol()),
		LocalPort:   rp.Config.LocalPort,
		ConnectedAt: &rp.StartedAt,
		BytesIn:     bytesIn,
		BytesOut:    bytesOut,
		ActiveConns: int(activeConns),
	}
}

// AllStatuses returns status for all proxy configs.
func (pm *ProxyManager) AllStatuses(cfg *models.ConfigFile) []models.ProxyStatus {
	pm.mu.RLock()
	defer pm.mu.RUnlock()

	statuses := make([]models.ProxyStatus, 0, len(cfg.Proxies))
	for _, p := range cfg.Proxies {
		if rp, exists := pm.proxies[p.ID]; exists {
			bytesIn, bytesOut, activeConns := rp.Server.Stats()
			statuses = append(statuses, models.ProxyStatus{
				ProxyID:     p.ID,
				Running:     true,
				Type:        models.ProxyType(rp.Server.Protocol()),
				LocalPort:   p.LocalPort,
				ConnectedAt: &rp.StartedAt,
				BytesIn:     bytesIn,
				BytesOut:    bytesOut,
				ActiveConns: int(activeConns),
			})
		} else {
			statuses = append(statuses, models.ProxyStatus{
				ProxyID:   p.ID,
				Running:   false,
				Type:      p.Type,
				LocalPort: p.LocalPort,
			})
		}
	}
	return statuses
}

// RunningCount returns the number of running proxies.
func (pm *ProxyManager) RunningCount() int {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	return len(pm.proxies)
}

// Shutdown stops all running proxies gracefully.
func (pm *ProxyManager) Shutdown() {
	singbox.Stop()
	pm.mu.Lock()
	defer pm.mu.Unlock()

	for id, rp := range pm.proxies {
		log.Printf("[manager] shutting down proxy: %s", rp.Config.Name)
		rp.Server.Stop()
		if rp.Chain != nil { rp.Chain.Close() }
		delete(pm.proxies, id)
	}
}

