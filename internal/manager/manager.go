package manager

import (
	"fmt"
	"log"
	"sync"
	"time"

	"ssh-proxy/internal/config"
	"ssh-proxy/internal/models"
	proxy "ssh-proxy/internal/proxy"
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

	if len(proxyCfg.Hops) == 0 {
		return fmt.Errorf("proxy requires at least one hop")
	}

	// Resolve server configs for each hop
	servers := make([]*models.Server, len(proxyCfg.Hops))
	for i, hop := range proxyCfg.Hops {
		s := config.GetServer(cfg, hop.ServerID)
		if s == nil {
			return fmt.Errorf("server %s not found", hop.ServerID)
		}
		servers[i] = s
	}

	// Build SSH chain
	log.Printf("[manager] building chain for proxy %s (%d hops)", proxyCfg.Name, len(servers))
	chain, err := sshclient.BuildChain(servers)
	if err != nil {
		return fmt.Errorf("build chain: %w", err)
	}

	// Prepare proxy auth (optional)
	var auth *proxy.Auth
	if proxyCfg.AuthUser != "" {
		auth = &proxy.Auth{User: proxyCfg.AuthUser, Pass: proxyCfg.AuthPass}
	}

	protocol := string(proxyCfg.Type)
	if protocol == "" {
		protocol = "socks5"
	}

	// Determine bind address
	bindHost := "127.0.0.1"
	if proxyCfg.LanAccess {
		bindHost = "0.0.0.0"
	}

	// Start proxy server with selected protocol
	srv := proxy.New(chain, protocol, auth)
	if err := srv.Start(bindHost, proxyCfg.LocalPort); err != nil {
		chain.Close()
		return fmt.Errorf("start %s proxy: %w", protocol, err)
	}

	pm.proxies[proxyCfg.ID] = &RunningProxy{
		Config:    *proxyCfg,
		Chain:     chain,
		Server:    srv,
		StartedAt: time.Now(),
	}

	log.Printf("[manager] proxy %s (%s) started on port %d", proxyCfg.Name, protocol, proxyCfg.LocalPort)
	return nil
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
	rp.Chain.Close()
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
	pm.mu.Lock()
	defer pm.mu.Unlock()

	for id, rp := range pm.proxies {
		log.Printf("[manager] shutting down proxy: %s", rp.Config.Name)
		rp.Server.Stop()
		rp.Chain.Close()
		delete(pm.proxies, id)
	}
}
