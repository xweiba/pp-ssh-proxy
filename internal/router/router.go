package router

import (
	"encoding/json"
	"os"
	"fmt"
	"log"
	"net"
	"sync"
	"time"
)

// SmartRouter implements intelligent request routing.
type SmartRouter struct {
	pool      *Pool
	cache     *DomainCache
	fails     map[string]time.Time
	failMu    sync.Mutex
	LastNode  string
	LastName  string
	lastMu    sync.RWMutex
	routeLog  []RouteStep
	overrides map[string]string
}

// NewSmartRouter creates a new smart router.
func NewSmartRouter() *SmartRouter {
	return &SmartRouter{
		pool:      NewPool(),
		cache:     NewDomainCache(5000),
		fails:     make(map[string]time.Time),
		overrides: make(map[string]string),
	}
}

func (r *SmartRouter) recordFail(nodeID string) {
	r.failMu.Lock()
	r.fails[nodeID] = time.Now()
	r.failMu.Unlock()
}

func (r *SmartRouter) clearFail(nodeID string) {
	r.failMu.Lock()
	delete(r.fails, nodeID)
	r.failMu.Unlock()
}

func (r *SmartRouter) isFailed(nodeID string) bool {
	r.failMu.Lock()
	defer r.failMu.Unlock()
	t, ok := r.fails[nodeID]
	if !ok {
		return false
	}
	return time.Since(t) < 30*time.Second // 30s cooldown
}

// dialWithTimeout wraps a dialer call with a timeout.
func dialWithTimeout(d Dialer, network, addr string, timeout time.Duration) (net.Conn, error) {
	type result struct {
		conn net.Conn
		err  error
	}
	ch := make(chan result, 1)
	go func() {
		conn, err := d.Dial(network, addr)
		ch <- result{conn, err}
	}()
	select {
	case r := <-ch:
		return r.conn, r.err
	case <-time.After(timeout):
		return nil, fmt.Errorf("dial timeout after %v", timeout)
	}
}

// Pool returns the node pool.
func (r *SmartRouter) Pool() *Pool { return r.pool }

// Cache returns the domain cache.
func (r *SmartRouter) Cache() *DomainCache { return r.cache }

// GetLastNode returns the last used node info.
func (r *SmartRouter) GetLastNode() (id, name string) {
	r.lastMu.RLock()
	defer r.lastMu.RUnlock()
	return r.LastNode, r.LastName
}

func (r *SmartRouter) setLastNode(id, name string) {
	r.lastMu.Lock()
	r.LastNode = id
	r.LastName = name
	r.lastMu.Unlock()
}

// RouteStep records one routing attempt.
type RouteStep struct {
	Node     string
	NodeName string
	Success  bool
	Error    string
}

// GetRouteLog returns the steps taken for the last Dial call.
func (r *SmartRouter) GetRouteLog() []RouteStep {
	r.lastMu.RLock()
	defer r.lastMu.RUnlock()
	return r.routeLog
}


func (r *SmartRouter) recordStep(node, name string, success bool, errStr string) {
	r.lastMu.Lock()
	r.routeLog = append(r.routeLog, RouteStep{Node: node, NodeName: name, Success: success, Error: errStr})
	r.lastMu.Unlock()
}

func (r *SmartRouter) clearRouteLog() {
	r.lastMu.Lock()
	r.routeLog = nil
	r.lastMu.Unlock()
}

// AddNode adds a node to the pool.
func (r *SmartRouter) AddNode(id, name, protocol string, dialer Dialer) {
	r.pool.Add(PoolNode{ID: id, Name: name, Protocol: protocol, Dialer: dialer})
}

// Dial routes a connection to the best node for the given address.
func (r *SmartRouter) Dial(network, addr string) (net.Conn, error) {
	domain := extractDomain(addr)
	r.clearRouteLog()

	// 0. Private/internal IPs → force direct
	if isPrivateHost(domain) {
		conn, err := net.DialTimeout(network, addr, 5*time.Second)
		if err == nil {
			return conn, nil
		}
	}

	// 0.5 Check route overrides (from routes.json)
	if node := r.pool.Get(r.overrideNode(domain)); node != nil {
		conn, err := node.Dialer.Dial(network, addr)
		if err == nil {
			r.setLastNode(node.ID, node.Name)
			return conn, nil
		}
	}

	// 1. Check domain cache
	entry := r.cache.Get(domain)
	if entry != nil && entry.Failures == 0 {
		r.cache.RecordHit(domain)
		// Try cached route
		if entry.BestNode == "direct" {
			conn, err := net.DialTimeout(network, addr, 5*time.Second)
			if err == nil {
				r.setLastNode("direct", "直连")
				return conn, nil
			}
			r.cache.RecordFailure(domain)
		} else if node := r.pool.Get(entry.BestNode); node != nil {
			conn, err := node.Dialer.Dial(network, addr)
			if err == nil {
				return conn, nil
			}
			r.cache.RecordFailure(domain)
		}
	}

	// 2. Try direct first (default strategy)
	start := time.Now()
	conn, err := net.DialTimeout(network, addr, 5*time.Second)
	if err == nil {
		r.cache.Set(domain, "direct", "直连", time.Since(start), 0)
		r.setLastNode("direct", "直连")
		r.recordStep("direct", "直连", true, "")
		return conn, nil
	}
	r.recordStep("direct", "直连", false, err.Error())

	// 3. Fallback: try nodes with timeout (max 10 total attempts, 2s each)
	attempts := 0
	deadline := time.Now().Add(12 * time.Second)
	for _, node := range r.pool.All() {
		if attempts >= 10 || time.Now().After(deadline) {
			break
		}
		if r.isFailed(node.ID) {
			continue
		}
		attempts++
		conn, err := dialWithTimeout(node.Dialer, network, addr, 2*time.Second)
		if err == nil {
			r.cache.Set(domain, node.ID, node.Name, 0, 0)
			r.clearFail(node.ID)
			r.setLastNode(node.ID, node.Name)
			r.recordStep(node.ID, node.Name, true, "")
			log.Printf("[router] %s → %s (via %s)", domain, node.Name, node.Protocol)
			return conn, nil
		}
		r.recordFail(node.ID)
		r.recordStep(node.ID, node.Name, false, err.Error())
	}

	// 4. All failed, try direct one more time
	conn, err = net.DialTimeout(network, addr, 10*time.Second)
	if err == nil {
		return conn, nil
	}

	return nil, fmt.Errorf("router: all routes failed for %s", addr)
}

func isPrivateHost(host string) bool {
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	return ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast()
}

// extractDomain extracts the hostname from addr (host:port).
func extractDomain(addr string) string {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	return host
}


// SetOverride sets a domain routing override.
func (r *SmartRouter) LoadOverrides() {
	home, _ := os.UserHomeDir()
	data, err := os.ReadFile(home + "/.ssh-proxy/routes.json")
	if err != nil {
		return
	}
	var ovs []struct {
		Domain string `json:"domain"`
		Node   string `json:"node"`
	}
	if json.Unmarshal(data, &ovs) != nil {
		return
	}
	for _, o := range ovs {
		r.overrides[o.Domain] = o.Node
	}
}

func (r *SmartRouter) SetOverride(domain, nodeID string) { r.overrides[domain] = nodeID }

func (r *SmartRouter) overrideNode(domain string) string {
	if r.overrides == nil { return "" }
	return r.overrides[domain]
}


// GetStats returns router statistics.
func (r *SmartRouter) GetStats() map[string]interface{} {
	total, top := r.cache.Stats()
	return map[string]interface{}{
		"nodes":       r.pool.Count(),
		"cacheEntries": total,
		"topDomains":  top,
	}
}
