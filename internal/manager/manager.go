package manager

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"ssh-proxy/internal/config"
	"ssh-proxy/internal/logger"
	"ssh-proxy/internal/models"
	"ssh-proxy/internal/protocolengine"
	proxy "ssh-proxy/internal/proxy"
	"ssh-proxy/internal/router"
	sshclient "ssh-proxy/internal/ssh"
	"ssh-proxy/internal/subscription"
)

type RunningProxy struct {
	Config    models.ProxyConfig
	Chain     *sshclient.Chain
	Router    *router.SmartRouter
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

	// Build Smart Router with all available nodes
	routerCfg := router.ConfigFromModel(cfg.SmartRouting)
	routerCfg.RuleGroups = cfg.RouteRules
	smartRouter := router.NewSmartRouter(routerCfg)
	smartRouter.LoadOverrides()
	smartRouter.SetTraceSink(func(sessionID string, trace router.DecisionTrace) {
		proxy.GetTracker().SetRouteTrace(sessionID, trace)
	})

	// Direct is a first-class candidate for the app-owned direct/proxy race.
	// SmartRouter still owns the final decision and records the full chain.
	smartRouter.AddNode("direct", "直连", "direct", &router.DirectDialer{})
	// Add SSH chain (if configured with hops)
	if len(servers) > 0 {
		chain, err := sshclient.BuildChain(servers)
		if err != nil {
			return fmt.Errorf("build chain: %w", err)
		}
		chainID := proxyCfg.ID
		smartRouter.AddNode(chainID, "SSH: "+proxyCfg.Name, "ssh", chain)
	}

	// 3. Add all other nodes from config. Apply the same name-exclude
	// rules used at subscription import time so stale/configured status
	// entries (for example "剩余 ...") cannot become routable nodes. Route
	// candidates are ordered by a conservative protocol preference so the smart
	// router reaches nodes that can complete real HTTPS requests quickly instead
	// of spending the browser's SOCKS handshake timeout on many TCP-only failures.
	routeServers := append([]models.Server(nil), cfg.Servers...)
	sort.SliceStable(routeServers, func(i, j int) bool {
		return routePriority(routeServers[i]) < routePriority(routeServers[j])
	})
	for _, s := range routeServers {
		if keyword, matched := subscription.MatchNameKeyword(s.Name, cfg.Subscription.ExcludeNameKeywords); matched {
			logger.Proxy().Printf("[manager] skip filtered node id=%s name=%q protocol=%s keyword=%q", s.ID, logger.SafeNodeName(s.Name), s.Protocol, keyword)
			continue
		}
		if s.Protocol == "ssh-chain" && len(s.ChainNodes) > 0 {
			chainServers := make([]*models.Server, 0, len(s.ChainNodes))
			for _, refID := range s.ChainNodes {
				ref := config.GetServer(cfg, refID)
				if ref != nil {
					chainServers = append(chainServers, ref)
				}
			}
			if len(chainServers) > 0 {
				chain, err := sshclient.BuildChain(chainServers)
				if err == nil {
					smartRouter.AddNode(s.ID, s.Name, "ssh-chain", chain)
				}
			}
		} else if s.Protocol != "ssh" {
			dlr := createDialerForServer(&s)
			if dlr != nil {
				smartRouter.AddNode(s.ID, s.Name, s.Protocol, dlr)
			}
		}
	}

	logger.Proxy().Printf("[manager] smart router: %d nodes in pool", smartRouter.Pool().Count())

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
		Router:    smartRouter,
		Server:    srv,
		StartedAt: time.Now(),
	}

	logger.Proxy().Printf("[manager] proxy %s (%s) started on port %d", proxyCfg.Name, protocol, proxyCfg.LocalPort)
	return nil
}

// createDialerForServer creates a protocol-specific dialer.
func routePriority(s models.Server) int {
	priority := 100
	switch s.Protocol {
	case "trojan":
		priority = 0
	case "hysteria2", "hy2":
		priority = 10
	case "anytls":
		priority = 20
	case "ss", "vmess":
		priority = 30
	case "vless":
		priority = 40
	case "socks5", "http":
		priority = 50
	case "ssh", "ssh-chain":
		priority = 60
	}

	name := strings.ToLower(s.Name)
	host := strings.ToLower(s.Host)
	if strings.Contains(name, "ipv6") || strings.Contains(host, "ipv6") {
		priority += 5
	}
	return priority
}

func createDialerForServer(s *models.Server) router.Dialer {
	switch s.Protocol {
	case "ssh", "ssh-chain":
		return nil
	case "ss", "trojan", "vmess", "vless", "hysteria2", "hy2", "anytls", "socks5", "http":
		dialer, err := protocolengine.NewEmbeddedSingBoxDialer(*s)
		if err != nil {
			logger.Proxy().Printf("[protocol] node=%s protocol=%s embedded-singbox unavailable: %v", s.ID, s.Protocol, err)
			return &router.UnsupportedDialer{Protocol: s.Protocol, Reason: err.Error()}
		}
		logger.Proxy().Printf("[protocol] node=%s protocol=%s engine=embedded-singbox configured host=%s:%d network=%s security=%s flow=%s sni=%s serviceName=%s", s.ID, s.Protocol, s.Host, s.Port, s.Network, s.Security, s.Flow, logger.Redact(s.HostHeader), logger.Redact(s.ServiceName))
		return dialer
	case "ssr":
		logger.Proxy().Printf("[protocol] node=%s protocol=%s unsupported: SSR is not supported by embedded sing-box 1.13", s.ID, s.Protocol)
		return &router.UnsupportedDialer{Protocol: s.Protocol, Reason: "SSR is not supported by embedded sing-box 1.13"}
	default:
		logger.Proxy().Printf("[protocol] node=%s protocol=%s unsupported: unknown protocol", s.ID, s.Protocol)
		return &router.UnsupportedDialer{Protocol: s.Protocol, Reason: "unknown protocol"}
	}
}

// UpdateRouteRules hot-swaps route rule groups into all running smart routers.
func (pm *ProxyManager) UpdateRouteRules(groups []models.RouteRuleGroup) {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	for _, rp := range pm.proxies {
		if rp.Router != nil {
			rp.Router.SetRuleGroups(groups)
		}
	}
}

// RouteTraces returns recent smart routing decision traces from running routers.
func (pm *ProxyManager) RouteTraces() []router.DecisionTrace {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	var out []router.DecisionTrace
	for _, rp := range pm.proxies {
		if rp.Router != nil {
			out = append(out, rp.Router.Traces()...)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].StartedAt.After(out[j].StartedAt) })
	if len(out) > 200 {
		out = out[:200]
	}
	return out
}

// RouteTrace returns one decision trace by session ID.
func (pm *ProxyManager) RouteTrace(sessionID string) (router.DecisionTrace, bool) {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	for _, rp := range pm.proxies {
		if rp.Router == nil {
			continue
		}
		if tr, ok := rp.Router.GetTrace(sessionID); ok {
			return tr, true
		}
	}
	return router.DecisionTrace{}, false
}

// RouteHealth returns domain-scoped node health from running routers.
func (pm *ProxyManager) RouteHealth(domain string) []router.NodeHealthSnapshot {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	var out []router.NodeHealthSnapshot
	for _, rp := range pm.proxies {
		if rp.Router != nil {
			out = append(out, rp.Router.Health(domain)...)
		}
	}
	return out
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
	if rp.Router != nil {
		_ = rp.Router.Close()
	}
	if rp.Chain != nil {
		rp.Chain.Close()
	}
	delete(pm.proxies, proxyID)

	logger.Proxy().Printf("[manager] proxy stopped: %s", rp.Config.Name)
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
		logger.Proxy().Printf("[manager] shutting down proxy: %s", rp.Config.Name)
		rp.Server.Stop()
		if rp.Router != nil {
			_ = rp.Router.Close()
		}
		if rp.Chain != nil {
			rp.Chain.Close()
		}
		delete(pm.proxies, id)
	}
}
