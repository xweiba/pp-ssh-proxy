package router

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"ssh-proxy/internal/config"
	"ssh-proxy/internal/logger"
	"ssh-proxy/internal/models"
)

// SmartRouter implements intelligent app-owned request routing.
type SmartRouter struct {
	pool      *Pool
	cache     *DomainCache
	overrides map[string]string
	cfg       Config

	mu                 sync.RWMutex
	traces             map[string]*DecisionTrace
	domainHealth       map[string]map[string]*nodeHealth
	lastProbe          map[string]time.Time
	probeRunning       map[string]bool
	probeTraces        map[string]*ProbeTrace
	probeSessions      map[string]map[string]bool
	probeSem           chan struct{}
	traceSink          func(string, DecisionTrace)
	ruleGroups         []models.RouteRuleGroup
	domainOwners       map[string]string
	nodeDomains        map[string]map[string]time.Time
	directCooldown     map[string]time.Time
	domainSelectCursor map[string]int
}

const backgroundProbeCooldownFailureThreshold = 2

type nodeHealth struct {
	Status        string
	CooldownUntil time.Time
	LastError     string
	FailCount     int
	LastLatency   time.Duration
	LastSpeedMbps float64
	DownloadBytes int64
	LastSuccessAt time.Time
	LastFailureAt time.Time
}

func probeConcurrency(cfg Config) int {
	if cfg.GlobalProbeConcurrency > 0 {
		return cfg.GlobalProbeConcurrency
	}
	return DefaultConfig().GlobalProbeConcurrency
}

func domainProbeConcurrency(cfg Config) int {
	global := probeConcurrency(cfg)
	if cfg.DomainProbeConcurrency > 0 {
		if cfg.DomainProbeConcurrency > global {
			return global
		}
		return cfg.DomainProbeConcurrency
	}
	def := DefaultConfig().DomainProbeConcurrency
	if def <= 0 {
		def = 2
	}
	if def > global {
		return global
	}
	return def
}

// NewSmartRouter creates a new smart router.
func NewSmartRouter(opts ...Config) *SmartRouter {
	cfg := DefaultConfig()
	if len(opts) > 0 {
		cfg = opts[0]
	}
	return &SmartRouter{
		pool:               NewPool(),
		cache:              NewDomainCache(5000),
		overrides:          make(map[string]string),
		cfg:                cfg,
		traces:             make(map[string]*DecisionTrace),
		domainHealth:       make(map[string]map[string]*nodeHealth),
		lastProbe:          make(map[string]time.Time),
		probeRunning:       make(map[string]bool),
		probeTraces:        make(map[string]*ProbeTrace),
		probeSessions:      make(map[string]map[string]bool),
		probeSem:           make(chan struct{}, probeConcurrency(cfg)),
		ruleGroups:         normalizeRuleGroups(cfg.RuleGroups),
		domainOwners:       make(map[string]string),
		nodeDomains:        make(map[string]map[string]time.Time),
		directCooldown:     make(map[string]time.Time),
		domainSelectCursor: make(map[string]int),
	}
}

// SetRuleGroups replaces the domain-scoped include/exclude groups used for future decisions.
func (r *SmartRouter) SetRuleGroups(groups []models.RouteRuleGroup) {
	r.mu.Lock()
	r.ruleGroups = normalizeRuleGroups(groups)
	r.mu.Unlock()
}

// SetTraceSink registers a callback for per-session trace updates.
func (r *SmartRouter) SetTraceSink(fn func(string, DecisionTrace)) {
	r.mu.Lock()
	r.traceSink = fn
	r.mu.Unlock()
}

func (r *SmartRouter) emitTraceLocked(sessionID string) {
	if r.traceSink == nil || !r.cfg.DecisionTraceEnabled {
		return
	}
	tr := cloneTrace(r.traces[sessionID])
	go r.traceSink(sessionID, tr)
}

func cloneProbeTrace(p *ProbeTrace) *ProbeTrace {
	if p == nil {
		return nil
	}
	cp := *p
	cp.Nodes = append([]ProbeNodeResult{}, p.Nodes...)
	return &cp
}

func cloneTrace(t *DecisionTrace) DecisionTrace {
	if t == nil {
		return DecisionTrace{}
	}
	cp := *t
	cp.DecisionSteps = append([]DecisionStep{}, t.DecisionSteps...)
	cp.SkippedNodes = append([]SkippedNode{}, t.SkippedNodes...)
	cp.DomainPolicy = append([]NodeHealthSnapshot{}, t.DomainPolicy...)
	if t.DirectResult != nil {
		d := *t.DirectResult
		cp.DirectResult = &d
	}
	if t.ProxyResult != nil {
		p := *t.ProxyResult
		cp.ProxyResult = &p
	}
	if t.BackgroundProbe != nil {
		cp.BackgroundProbe = cloneProbeTrace(t.BackgroundProbe)
	}
	return cp
}

func (r *SmartRouter) newTrace(sessionID, network, addr string) *DecisionTrace {
	domain := extractDomain(addr)
	domainKey := NormalizeDomain(domain)
	now := time.Now()
	if sessionID == "" {
		sessionID = uuid.New().String()[:8]
	}
	tr := &DecisionTrace{
		SessionID:    sessionID,
		Target:       addr,
		Domain:       domain,
		DomainKey:    domainKey,
		StartedAt:    now,
		UpdatedAt:    now,
		DecisionMode: r.cfg.Mode,
		DecisionSteps: []DecisionStep{{
			At: now, Stage: "start", Path: network,
			Message: fmt.Sprintf("target=%s domainKey=%s mode=%s", addr, domainKey, r.cfg.Mode),
		}},
	}
	tr.DomainPolicy = r.healthSnapshots(domainKey)
	return tr
}

func (r *SmartRouter) updateTrace(sessionID string, fn func(*DecisionTrace)) {
	r.mu.Lock()
	tr := r.traces[sessionID]
	if tr != nil {
		fn(tr)
		tr.UpdatedAt = time.Now()
		r.emitTraceLocked(sessionID)
	}
	r.mu.Unlock()
}

func (r *SmartRouter) addStep(sessionID, stage, path, msg string, node *PoolNode, status string, err error) {
	r.updateTrace(sessionID, func(tr *DecisionTrace) {
		step := DecisionStep{At: time.Now(), Stage: stage, Path: path, Message: msg, Status: status}
		if node != nil {
			step.NodeID = node.ID
			step.NodeName = node.Name
		}
		if err != nil {
			step.Error = err.Error()
		}
		tr.DecisionSteps = append(tr.DecisionSteps, step)
	})
}

// Pool returns the node pool.
func (r *SmartRouter) Pool() *Pool { return r.pool }

// Close releases resources owned by route node dialers.
func (r *SmartRouter) Close() error { return r.pool.Close() }

// Cache returns the domain cache.
func (r *SmartRouter) Cache() *DomainCache { return r.cache }

// AddNode adds a node to the pool.
func (r *SmartRouter) AddNode(id, name, protocol string, dialer Dialer) {
	r.pool.Add(PoolNode{ID: id, Name: name, Protocol: protocol, Dialer: dialer})
}

// Dial routes a connection without a caller-provided session ID.
func (r *SmartRouter) Dial(network, addr string) (net.Conn, error) {
	return r.DialWithSession(uuid.New().String()[:8], network, addr)
}

type dialOutcome struct {
	path    string
	node    *PoolNode
	source  string
	conn    net.Conn
	latency time.Duration
	err     error
}

// DialWithSession routes a connection and tags every decision with sessionID.
func (r *SmartRouter) DialWithSession(sessionID, network, addr string) (net.Conn, error) {
	tr := r.newTrace(sessionID, network, addr)
	r.mu.Lock()
	r.traces[sessionID] = tr
	r.emitTraceLocked(sessionID)
	r.mu.Unlock()

	domain := tr.Domain
	domainKey := tr.DomainKey
	logger.Proxy().Printf("[router] session=%s start target=%s domain=%s domainKey=%s mode=%s", sessionID, addr, domain, domainKey, r.cfg.Mode)

	if isPrivateHost(domain) {
		start := time.Now()
		conn, err := net.DialTimeout(network, addr, 5*time.Second)
		lat := time.Since(start)
		if err != nil {
			r.finishTrace(sessionID, "", "", "", "private direct failed", &PathResult{Path: "direct", Status: "failed", Latency: lat, Error: err.Error()}, nil)
			return nil, err
		}
		dr := &PathResult{Path: "direct", Status: "success", Latency: lat}
		r.cache.Set(domainKey, "direct", "直连", lat, 0)
		r.finishTrace(sessionID, "direct", "direct", "直连", "private/internal host", dr, nil)
		return conn, nil
	}

	probeStarted := false
	startBackgroundProbe := func() {
		if probeStarted {
			return
		}
		probeStarted = true
		r.maybeStartBackgroundProbe(sessionID, network, addr, domainKey)
	}

	// Explicit override remains highest-priority and is not raced with direct.
	overrideID := r.overrideNode(domainKey)
	if overrideID == "" {
		overrideID = r.overrideNode(domain)
	}
	if overrideID != "" {
		if node := r.pool.Get(overrideID); node != nil {
			startBackgroundProbe()
			return r.dialSingleOverride(sessionID, network, addr, domainKey, node)
		}
		r.addStep(sessionID, "override", "proxy", "override node not found", &PoolNode{ID: overrideID, Name: overrideID}, "skipped", fmt.Errorf("override node not found"))
	}

	if r.cfg.Mode == "proxy_first" {
		if node, source := r.selectProxyCandidate(sessionID, domainKey); node != nil {
			startBackgroundProbe()
			out := r.dialProxy(sessionID, network, addr, domainKey, node, source)
			if out.err == nil {
				pr := pathResult(out)
				r.finishTrace(sessionID, "proxy", node.ID, node.Name, "proxy_first", nil, pr)
				return out.conn, nil
			}
		}
	}

	// Default and strict direct-first: direct and best proxy start together, unless
	// this domain recently completed with no response data over direct.
	var directCh chan dialOutcome
	var proxyCh chan dialOutcome
	if until, cooling := r.directCooling(domainKey); cooling {
		r.addStep(sessionID, "direct", "direct", fmt.Sprintf("direct skipped because previous direct attempt failed or got no response data; cooldown until %s", until.Format(time.RFC3339)), nil, "cooldown", nil)
		startBackgroundProbe()
	} else {
		directCh = make(chan dialOutcome, 1)
		go func() { directCh <- r.dialDirect(network, addr, r.directWindow()) }()
	}

	var proxyNode *PoolNode
	if node, source := r.selectProxyCandidate(sessionID, domainKey); node != nil {
		proxyNode = node
		proxyCh = make(chan dialOutcome, 1)
		go func() { proxyCh <- r.dialProxy(sessionID, network, addr, domainKey, node, source) }()
	}

	window := r.directWindow()
	timer := time.NewTimer(window)
	defer timer.Stop()
	var directRes *dialOutcome
	var proxyRes *dialOutcome
	directFailureRecorded := false
	recordDirectFailureOnce := func(err error) {
		if directFailureRecorded || directCh == nil {
			return
		}
		directFailureRecorded = true
		r.recordDirectFailure(domainKey, err)
	}

	for {
		select {
		case out := <-directCh:
			directRes = &out
			dr := pathResult(out)
			r.updateTrace(sessionID, func(tr *DecisionTrace) { tr.DirectResult = dr })
			if out.err == nil {
				if proxyRes != nil && proxyRes.conn != nil {
					_ = proxyRes.conn.Close()
				}
				r.cache.Set(domainKey, "direct", "直连", out.latency, 0)
				r.finishTrace(sessionID, "direct", "direct", "直连", fmt.Sprintf("direct completed within %s", window), dr, nil)
				logger.Proxy().Printf("[router] session=%s selected path=direct domainKey=%s latency=%s", sessionID, domainKey, out.latency)
				return out.conn, nil
			}
			recordDirectFailureOnce(out.err)
			// Direct already failed; if proxy has succeeded, use it immediately.
			if proxyRes != nil && proxyRes.err == nil {
				startBackgroundProbe()
				pr := pathResult(*proxyRes)
				r.finishTrace(sessionID, "proxy", proxyRes.node.ID, proxyRes.node.Name, "direct failed; proxy ready", dr, pr)
				return proxyRes.conn, nil
			}
		case out := <-proxyCh:
			proxyRes = &out
			proxyCh = nil
			pr := pathResult(out)
			r.updateTrace(sessionID, func(tr *DecisionTrace) { tr.ProxyResult = pr })
			if directCh == nil {
				if out.err == nil {
					startBackgroundProbe()
					r.finishTrace(sessionID, "proxy", out.node.ID, out.node.Name, "direct in cooldown; proxy completed", nil, pr)
					return out.conn, nil
				}
				return r.failAll(sessionID, addr, nil, out.err)
			}
			if out.err != nil && directRes != nil && directRes.err != nil {
				return r.failAll(sessionID, addr, directRes.err, out.err)
			}
		case <-timer.C:
			startBackgroundProbe()
			if directCh != nil && directRes == nil {
				r.addStep(sessionID, "direct_window", "direct", fmt.Sprintf("direct did not finish within %s", window), nil, "timeout", nil)
			}
			if proxyRes != nil && proxyRes.err == nil {
				recordDirectFailureOnce(fmt.Errorf("direct did not finish within %s before proxy was selected", window))
				pr := pathResult(*proxyRes)
				r.finishTrace(sessionID, "proxy", proxyRes.node.ID, proxyRes.node.Name, "direct window expired; proxy ready", nil, pr)
				return proxyRes.conn, nil
			}

			// After the direct-first window expires, do not block only on the
			// proxy path. A slightly-late direct success is still better UX than
			// waiting for a slow or dead proxy until its full timeout. Keep both
			// remaining paths racing and return the first usable connection.
			for (directCh != nil && directRes == nil) || (proxyNode != nil && proxyRes == nil && proxyCh != nil) {
				select {
				case out := <-directCh:
					directRes = &out
					dr := pathResult(out)
					r.updateTrace(sessionID, func(tr *DecisionTrace) { tr.DirectResult = dr })
					if out.err == nil {
						if proxyRes != nil && proxyRes.conn != nil {
							_ = proxyRes.conn.Close()
						}
						r.cache.Set(domainKey, "direct", "直连", out.latency, 0)
						reason := "direct succeeded after direct window before proxy completed"
						if proxyNode == nil {
							reason = "no proxy candidate"
						}
						r.finishTrace(sessionID, "direct", "direct", "直连", reason, dr, nil)
						return out.conn, nil
					}
					recordDirectFailureOnce(out.err)
					if proxyRes != nil && proxyRes.err == nil {
						pr := pathResult(*proxyRes)
						r.finishTrace(sessionID, "proxy", proxyRes.node.ID, proxyRes.node.Name, "direct failed; proxy ready", dr, pr)
						return proxyRes.conn, nil
					}
				case out := <-proxyCh:
					proxyRes = &out
					proxyCh = nil
					pr := pathResult(out)
					r.updateTrace(sessionID, func(tr *DecisionTrace) { tr.ProxyResult = pr })
					if out.err == nil {
						recordDirectFailureOnce(fmt.Errorf("direct did not finish within %s before proxy was selected", window))
						r.finishTrace(sessionID, "proxy", out.node.ID, out.node.Name, "direct window expired; proxy completed first", nil, pr)
						return out.conn, nil
					}
					if directRes != nil && directRes.err == nil {
						dr := pathResult(*directRes)
						r.finishTrace(sessionID, "direct", "direct", "直连", "proxy failed; direct succeeded", dr, pr)
						return directRes.conn, nil
					}
				}
			}

			if directRes != nil && directRes.err == nil {
				dr := pathResult(*directRes)
				r.finishTrace(sessionID, "direct", "direct", "直连", "proxy unavailable; direct succeeded", dr, nil)
				return directRes.conn, nil
			}
			if proxyRes != nil && proxyRes.err == nil {
				recordDirectFailureOnce(firstErr(directRes))
				pr := pathResult(*proxyRes)
				r.finishTrace(sessionID, "proxy", proxyRes.node.ID, proxyRes.node.Name, "direct failed; proxy succeeded", nil, pr)
				return proxyRes.conn, nil
			}
			recordDirectFailureOnce(firstErr(directRes))
			return r.failAll(sessionID, addr, firstErr(directRes), firstErr(proxyRes))
		}
	}
}

func firstErr(out *dialOutcome) error {
	if out == nil {
		return fmt.Errorf("not completed")
	}
	return out.err
}

func pathResult(out dialOutcome) *PathResult {
	pr := &PathResult{Path: out.path, CandidateSource: out.source, Status: "success", Latency: out.latency}
	if out.node != nil {
		pr.NodeID = out.node.ID
		pr.NodeName = out.node.Name
		pr.Protocol = out.node.Protocol
	}
	if out.err != nil {
		pr.Status = "failed"
		pr.Error = out.err.Error()
	}
	return pr
}

func (r *SmartRouter) directWindow() time.Duration {
	w := r.cfg.DirectFirstWindow
	if r.cfg.Mode == "strict_direct_first" {
		w = r.cfg.DirectFirstMaxWindow
	}
	if w <= 0 {
		w = 300 * time.Millisecond
	}
	return w
}

func (r *SmartRouter) directCooling(domainKey string) (time.Time, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	until, ok := r.directCooldown[domainKey]
	if !ok || until.IsZero() {
		return time.Time{}, false
	}
	if time.Now().After(until) {
		delete(r.directCooldown, domainKey)
		return time.Time{}, false
	}
	return until, true
}

func (r *SmartRouter) recordDirectFailure(domainKey string, err error) {
	if err == nil {
		err = fmt.Errorf("direct session failed")
	}
	now := time.Now()
	until := now.Add(r.cfg.NodeCooldown)
	r.mu.Lock()
	r.directCooldown[domainKey] = until
	r.mu.Unlock()
	logger.Proxy().Printf("[router] direct_cooldown domainKey=%s cooldownUntil=%s error=%v", domainKey, until.Format(time.RFC3339), err)
}

func (r *SmartRouter) recordDirectSuccess(domainKey string) {
	r.mu.Lock()
	delete(r.directCooldown, domainKey)
	r.mu.Unlock()
}

func (r *SmartRouter) dialDirect(network, addr string, timeout time.Duration) dialOutcome {
	start := time.Now()
	conn, err := net.DialTimeout(network, addr, timeout)
	return dialOutcome{path: "direct", conn: conn, latency: time.Since(start), err: err}
}

func (r *SmartRouter) dialProxy(sessionID, network, addr, domainKey string, node *PoolNode, source string) dialOutcome {
	r.addStep(sessionID, "proxy_try", "proxy", "try proxy candidate from "+source, node, "running", nil)
	start := time.Now()
	conn, err := dialWithTimeout(node.Dialer, network, addr, 15*time.Second)
	lat := time.Since(start)
	if err != nil {
		r.recordNodeFailure(domainKey, *node, err)
		r.addStep(sessionID, "proxy_result", "proxy", "proxy failed", node, "failed", err)
		logger.Proxy().Printf("[router] session=%s failed domainKey=%s node=%s name=%q protocol=%s source=%s latency=%s error=%v", sessionID, domainKey, node.ID, node.Name, node.Protocol, source, lat, err)
		return dialOutcome{path: "proxy", node: node, source: source, latency: lat, err: err}
	}
	r.addStep(sessionID, "proxy_result", "proxy", "proxy dial succeeded; waiting for response data", node, "success", nil)
	logger.Proxy().Printf("[router] session=%s proxy_dial_ready domainKey=%s node=%s name=%q protocol=%s source=%s latency=%s", sessionID, domainKey, node.ID, node.Name, node.Protocol, source, lat)
	return dialOutcome{path: "proxy", node: node, source: source, conn: conn, latency: lat}
}

func (r *SmartRouter) dialSingleOverride(sessionID, network, addr, domainKey string, node *PoolNode) (net.Conn, error) {
	out := r.dialProxy(sessionID, network, addr, domainKey, node, "override")
	pr := pathResult(out)
	if out.err != nil {
		r.finishTrace(sessionID, "", node.ID, node.Name, "override failed", nil, pr)
		return nil, out.err
	}
	r.finishTrace(sessionID, "proxy", node.ID, node.Name, "override", nil, pr)
	return out.conn, nil
}

func mbps(bytes int64, duration time.Duration) float64 {
	if bytes <= 0 || duration <= 0 {
		return 0
	}
	return float64(bytes) * 8 / duration.Seconds() / 1_000_000
}

func sessionDataStatus(bytesIn int64, httpStatus int) string {
	switch {
	case httpStatus >= 400:
		return "http_error"
	case bytesIn > 0:
		return "success"
	default:
		return "no_data"
	}
}

func sessionResultMessage(status string) string {
	switch status {
	case "success":
		return "selected route produced response data"
	case "http_error":
		return "HTTP error from upstream"
	case "no_data":
		return "session completed without response data"
	default:
		return "session completed"
	}
}

// ReportSessionResult feeds the real end-of-session data outcome back into the
// router. A TCP/proxy dial is only provisional: the selected path is considered
// usable only after the browser receives response bytes and no visible HTTP
// error status is known.
func (r *SmartRouter) ReportSessionResult(sessionID string, bytesIn, bytesOut int64, httpStatus int, duration time.Duration) {
	status := sessionDataStatus(bytesIn, httpStatus)
	msg := sessionResultMessage(status)
	err := error(nil)
	if status != "success" {
		err = fmt.Errorf("%s", msg)
	}

	type selectedTrace struct {
		domainKey string
		finalPath string
		nodeID    string
		latency   time.Duration
	}
	var selected selectedTrace

	r.mu.RLock()
	tr := r.traces[sessionID]
	if tr == nil {
		r.mu.RUnlock()
		return
	}
	if tr.DataStatus != "" && tr.DataStatus != "pending" {
		r.mu.RUnlock()
		return
	}
	selected.domainKey = tr.DomainKey
	selected.finalPath = tr.FinalPath
	selected.nodeID = tr.SelectedNode
	if selected.finalPath == "proxy" {
		if tr.ProxyResult != nil {
			selected.nodeID = tr.ProxyResult.NodeID
			selected.latency = tr.ProxyResult.Latency
		}
	} else if selected.finalPath == "direct" {
		if tr.DirectResult != nil {
			selected.latency = tr.DirectResult.Latency
		}
	}
	r.mu.RUnlock()

	if selected.domainKey == "" {
		selected.domainKey = sessionID
	}

	if status == "success" {
		if selected.finalPath == "direct" {
			r.recordDirectSuccess(selected.domainKey)
		} else if selected.finalPath == "proxy" && selected.nodeID != "" {
			if node := r.pool.Get(selected.nodeID); node != nil {
				// A successful proxy dial only proves that the selected protocol
				// engine accepted the tunnel. With embedded sing-box this can be a
				// local in-process hand-off measured in microseconds, not the user's
				// observed request latency. Route health must be based on the
				// completed data-bearing session, otherwise a node that accepts TCP
				// quickly but stalls before response data pollutes the global
				// "fastest" pool for unrelated domains.
				lat := duration
				if lat <= 0 {
					lat = selected.latency
				}
				speed := mbps(bytesIn, duration)
				r.recordNodeSuccessMetrics(selected.domainKey, *node, lat, speed, bytesIn)
				r.cache.Set(selected.domainKey, node.ID, node.Name, lat, speed)
			}
		}
	} else {
		if selected.finalPath == "direct" || selected.nodeID == "direct" {
			r.cache.EvictIf(selected.domainKey, "direct")
			r.recordDirectFailure(selected.domainKey, err)
		} else if selected.finalPath == "proxy" && selected.nodeID != "" {
			r.cache.EvictIf(selected.domainKey, selected.nodeID)
			if node := r.pool.Get(selected.nodeID); node != nil {
				r.recordNodeFailure(selected.domainKey, *node, err)
			}
		}
	}

	r.updateTrace(sessionID, func(tr *DecisionTrace) {
		now := time.Now()
		tr.DataStatus = status
		tr.HTTPStatus = httpStatus
		tr.BytesIn = bytesIn
		tr.BytesOut = bytesOut
		tr.SessionDuration = duration
		tr.FinishedAt = &now
		if status != "success" {
			tr.FinalPath = "failed"
			tr.SelectedReason = msg
			if tr.DirectResult != nil && (selected.finalPath == "direct" || tr.DirectResult.Path == "direct") {
				tr.DirectResult.Status = "failed"
				tr.DirectResult.Error = msg
			}
			if tr.ProxyResult != nil && selected.finalPath == "proxy" {
				tr.ProxyResult.Status = "failed"
				tr.ProxyResult.Error = msg
			}
		} else if tr.SelectedReason == "" {
			tr.SelectedReason = msg
		}
		tr.DomainPolicy = r.healthSnapshotsLocked(tr.DomainKey)
		step := DecisionStep{At: now, Stage: "session_result", Path: selected.finalPath, Status: status, Message: msg, NodeID: tr.SelectedNode, NodeName: tr.SelectedName}
		if err != nil {
			step.Error = err.Error()
		}
		tr.DecisionSteps = append(tr.DecisionSteps, step)
	})
	logger.Proxy().Printf("[router] session=%s session_result domainKey=%s path=%s node=%s data_status=%s http_status=%d bytes_in=%d bytes_out=%d duration=%s", sessionID, selected.domainKey, selected.finalPath, selected.nodeID, status, httpStatus, bytesIn, bytesOut, duration)
}

func (r *SmartRouter) failAll(sessionID, addr string, directErr, proxyErr error) (net.Conn, error) {
	msg := fmt.Sprintf("router: all routes failed for %s", addr)
	if directErr != nil {
		msg += "; direct=" + directErr.Error()
	}
	if proxyErr != nil {
		msg += "; proxy=" + proxyErr.Error()
	}
	err := fmt.Errorf("%s", msg)
	r.updateTrace(sessionID, func(tr *DecisionTrace) {
		now := time.Now()
		tr.FinishedAt = &now
		tr.FinalPath = "failed"
		tr.SelectedReason = msg
		tr.DecisionSteps = append(tr.DecisionSteps, DecisionStep{At: now, Stage: "finish", Status: "failed", Error: err.Error(), Message: msg})
	})
	logger.Proxy().Printf("[router] session=%s all_routes_failed error=%v", sessionID, err)
	return nil, err
}

func (r *SmartRouter) finishTrace(sessionID, finalPath, selectedNode, selectedName, reason string, direct, proxy *PathResult) {
	r.updateTrace(sessionID, func(tr *DecisionTrace) {
		now := time.Now()
		tr.FinishedAt = &now
		tr.FinalPath = finalPath
		tr.SelectedNode = selectedNode
		tr.SelectedName = selectedName
		tr.SelectedReason = reason
		if direct != nil {
			tr.DirectResult = direct
		}
		if proxy != nil {
			tr.ProxyResult = proxy
		}
		tr.DomainPolicy = r.healthSnapshotsLocked(tr.DomainKey)
		tr.DecisionSteps = append(tr.DecisionSteps, DecisionStep{At: now, Stage: "finish", Path: finalPath, Status: "selected", NodeID: selectedNode, NodeName: selectedName, Message: reason})
	})
}

func (r *SmartRouter) selectProxyCandidate(sessionID, domainKey string) (*PoolNode, string) {
	candidates := r.filteredCandidates(sessionID, domainKey)
	if len(candidates) == 0 {
		r.addStep(sessionID, "candidate", "proxy", "no usable proxy candidate after rules/cooldown", nil, "skipped", nil)
		return nil, "none"
	}

	allowed := make(map[string]bool, len(candidates))
	for _, n := range candidates {
		allowed[n.ID] = true
	}
	if entry := r.cache.Get(domainKey); entry != nil && entry.Failures == 0 && entry.BestNode != "" && entry.BestNode != "direct" {
		if node := r.pool.Get(entry.BestNode); node != nil && allowed[node.ID] && !r.nodeCooling(domainKey, node.ID) {
			r.cache.RecordHit(domainKey)
			domainKnown := r.domainUsableCandidateCount(domainKey, candidates)
			if !r.cfg.LoadBalanceEnabled || domainKnown < 2 {
				reason := "reuse domain best node (same domain stickiness)"
				if r.cfg.LoadBalanceEnabled && domainKnown == 1 {
					reason = "reuse only known best node for this domain"
				}
				r.addStep(sessionID, "candidate", "proxy", reason, node, "selected", nil)
				return node, "domain_best"
			}
			r.addStep(sessionID, "candidate", "proxy", fmt.Sprintf("cached domain best available; balancing among %d fast nodes", domainKnown), node, "info", nil)
		}
		if node := r.pool.Get(entry.BestNode); node != nil && !allowed[node.ID] {
			r.addStep(sessionID, "candidate", "proxy", "cached domain best skipped by rule group", node, "skipped", nil)
		}
	}

	node, source := r.bestCandidateByHealthAndBalance(domainKey, candidates)
	if node == nil {
		return nil, "none"
	}
	r.addStep(sessionID, "candidate", "proxy", fmt.Sprintf("selected by %s among %d candidates", source, len(candidates)), node, "selected", nil)
	return node, source
}

func (r *SmartRouter) filteredCandidates(sessionID, domainKey string) []PoolNode {
	all := r.pool.All()
	candidates := make([]PoolNode, 0, len(all))
	for _, node := range all {
		if node.ID == "direct" {
			continue
		}
		if r.nodeCooling(domainKey, node.ID) {
			r.appendSkipped(sessionID, domainKey, node, "node cooling for this domain")
			continue
		}
		candidates = append(candidates, node)
	}
	return r.applyRuleGroups(sessionID, domainKey, candidates)
}

func (r *SmartRouter) applyRuleGroups(sessionID, domainKey string, candidates []PoolNode) []PoolNode {
	r.mu.RLock()
	groups := append([]models.RouteRuleGroup(nil), r.ruleGroups...)
	r.mu.RUnlock()
	if len(groups) == 0 || len(candidates) == 0 {
		return candidates
	}
	current := candidates
	for _, g := range groups {
		if !g.Enabled || strings.TrimSpace(g.Expression) == "" || (len(g.NodeIDs) == 0 && strings.TrimSpace(g.NodeExpression) == "") {
			continue
		}
		matched, err := MatchRuleExpression(g.Expression, domainKey)
		if err != nil {
			r.addStep(sessionID, "rule", "proxy", fmt.Sprintf("rule %q domain expression invalid: %v", g.Name, err), nil, "skipped", err)
			continue
		}
		if !matched {
			continue
		}
		ids := make(map[string]bool, len(g.NodeIDs))
		for _, id := range g.NodeIDs {
			ids[id] = true
		}
		before := len(current)
		filtered := make([]PoolNode, 0, len(current))
		mode := strings.ToLower(g.Mode)
		if mode == "" {
			mode = RuleModeInclude
		}
		for _, node := range current {
			nodeMatched := ids[node.ID]
			if !nodeMatched && strings.TrimSpace(g.NodeExpression) != "" {
				ok, err := MatchNodeSelector(g.NodeExpression, node)
				if err != nil {
					r.addStep(sessionID, "rule", "proxy", fmt.Sprintf("rule %q node expression invalid: %v", g.Name, err), nil, "skipped", err)
					continue
				}
				nodeMatched = ok
			}
			if (mode == RuleModeExclude && !nodeMatched) || (mode != RuleModeExclude && nodeMatched) {
				filtered = append(filtered, node)
			} else {
				reason := "excluded by route rule"
				if mode != RuleModeExclude {
					reason = "not included by route rule"
				}
				r.appendSkipped(sessionID, domainKey, node, fmt.Sprintf("%s %q", reason, g.Name))
			}
		}
		current = filtered
		r.addStep(sessionID, "rule", "proxy", fmt.Sprintf("matched rule %q mode=%s candidates %d→%d domain=%s node=%s ids=%d", g.Name, mode, before, len(current), g.Expression, g.NodeExpression, len(g.NodeIDs)), nil, "matched", nil)
	}
	return current
}

func (r *SmartRouter) domainUsableCandidateCount(domainKey string, candidates []PoolNode) int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	healthByNode := r.domainHealth[domainKey]
	if len(healthByNode) == 0 {
		return 0
	}
	count := 0
	for _, node := range candidates {
		h := healthByNode[node.ID]
		if h == nil || h.Status != "ok" || h.LastLatency <= 0 || r.isCoolingHealth(h) {
			continue
		}
		count++
	}
	return count
}

func (r *SmartRouter) bestCandidateByHealthAndBalance(domainKey string, candidates []PoolNode) (*PoolNode, string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cleanupBalanceLocked(time.Now())
	type scored struct {
		node          PoolNode
		latency       time.Duration
		penalty       time.Duration
		score         time.Duration
		speedMbps     float64
		effectiveMbps float64
		downloadBytes int64
		known         bool
		domainKnown   bool
		domains       int
	}
	scoredNodes := make([]scored, 0, len(candidates))
	for _, n := range candidates {
		lat := 10 * time.Second
		speed := float64(0)
		downloadBytes := int64(0)
		known := false
		domainKnown := false
		if h := r.domainHealth[domainKey][n.ID]; h != nil && h.Status == "ok" && h.LastLatency > 0 && !r.isCoolingHealth(h) {
			lat = h.LastLatency
			speed = h.LastSpeedMbps
			downloadBytes = h.DownloadBytes
			known = true
			domainKnown = true
		} else {
			for _, nodes := range r.domainHealth {
				if h := nodes[n.ID]; h != nil && h.Status == "ok" && h.LastLatency > 0 && !r.isCoolingHealth(h) {
					// Cross-domain fallback must be based on a route/probe that
					// actually received response data. A TCP-only success for another
					// domain only proves that the node can connect somewhere; using it
					// as a global best polluted first-request routing and caused HTTPS
					// tunnels to stall on nodes that never returned data.
					if h.DownloadBytes <= 0 {
						continue
					}
					if !known || h.LastLatency < lat {
						lat = h.LastLatency
						speed = h.LastSpeedMbps
						downloadBytes = h.DownloadBytes
						known = true
					}
				}
			}
		}
		domains := len(r.nodeDomains[n.ID])
		penalty := time.Duration(0)
		if r.cfg.LoadBalanceEnabled {
			penalty = time.Duration(domains) * r.cfg.LoadBalancePenalty
		}
		effectiveMbps := speed
		if r.cfg.LoadBalanceEnabled && speed > 0 && domains > 0 {
			effectiveMbps = speed / (1 + float64(domains)*0.15)
		}
		scoredNodes = append(scoredNodes, scored{node: n, latency: lat, penalty: penalty, score: lat + penalty, speedMbps: speed, effectiveMbps: effectiveMbps, downloadBytes: downloadBytes, known: known, domainKnown: domainKnown, domains: domains})
	}
	speedThreshold := r.cfg.SpeedProbeMinBytes
	if speedThreshold <= 0 {
		speedThreshold = 50 * 1024
	}
	hasLargeSpeed := false
	for _, n := range scoredNodes {
		if n.known && n.downloadBytes >= speedThreshold && n.speedMbps > 0 {
			hasLargeSpeed = true
			break
		}
	}
	sort.SliceStable(scoredNodes, func(i, j int) bool {
		if scoredNodes[i].known != scoredNodes[j].known {
			return scoredNodes[i].known
		}
		if scoredNodes[i].domainKnown != scoredNodes[j].domainKnown {
			return scoredNodes[i].domainKnown
		}
		if hasLargeSpeed {
			if scoredNodes[i].effectiveMbps != scoredNodes[j].effectiveMbps {
				return scoredNodes[i].effectiveMbps > scoredNodes[j].effectiveMbps
			}
			return scoredNodes[i].latency < scoredNodes[j].latency
		}
		if scoredNodes[i].score == scoredNodes[j].score {
			return scoredNodes[i].latency < scoredNodes[j].latency
		}
		return scoredNodes[i].score < scoredNodes[j].score
	})
	if len(scoredNodes) == 0 {
		return nil, "none"
	}
	chosen := scoredNodes[0]
	balancedPoolSize := 0
	if r.cfg.LoadBalanceEnabled && chosen.known {
		eligible := make([]scored, 0, len(scoredNodes))
		if hasLargeSpeed && chosen.effectiveMbps > 0 {
			minEffectiveSpeed := chosen.effectiveMbps * 0.75
			for _, n := range scoredNodes {
				if !n.domainKnown || n.downloadBytes < speedThreshold || n.speedMbps <= 0 {
					continue
				}
				if n.effectiveMbps >= minEffectiveSpeed {
					eligible = append(eligible, n)
				}
			}
		} else if chosen.latency > 0 && chosen.latency < 10*time.Second {
			maxLatency := chosen.latency * 2
			if floor := chosen.latency + 100*time.Millisecond; maxLatency < floor {
				maxLatency = floor
			}
			for _, n := range scoredNodes {
				if !n.known || n.latency <= 0 || n.latency > maxLatency {
					continue
				}
				// Prefer domain-specific measurements; only fall back to global
				// health when no domain probe has succeeded yet.
				if chosen.domainKnown && !n.domainKnown {
					continue
				}
				eligible = append(eligible, n)
			}
		}
		if len(eligible) > 1 {
			cursor := r.domainSelectCursor[domainKey]
			chosen = eligible[cursor%len(eligible)]
			r.domainSelectCursor[domainKey] = cursor + 1
			balancedPoolSize = len(eligible)
		}
	}
	src := "default_order"
	chosenHasLargeSpeed := chosen.downloadBytes >= speedThreshold && chosen.speedMbps > 0
	if chosen.domainKnown && chosenHasLargeSpeed {
		src = "domain_speed_best"
	} else if chosen.domainKnown {
		src = "domain_latency_best"
	} else if chosen.known && chosenHasLargeSpeed {
		src = "global_speed_best"
	} else if chosen.known {
		src = "global_fastest"
	}
	if r.cfg.LoadBalanceEnabled && chosen.known {
		src += "+load_balanced"
		if balancedPoolSize > 1 {
			src += fmt.Sprintf("(%d)", balancedPoolSize)
		}
	}
	n := chosen.node
	return &n, src
}

func (r *SmartRouter) globalFastest(domainKey string) *PoolNode {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var bestID string
	var best time.Duration
	for d, nodes := range r.domainHealth {
		_ = d
		for id, h := range nodes {
			if h.Status != "ok" || h.LastLatency <= 0 {
				continue
			}
			if r.isCoolingHealth(h) {
				continue
			}
			if bestID == "" || h.LastLatency < best {
				bestID = id
				best = h.LastLatency
			}
		}
	}
	if bestID == "" {
		return nil
	}
	return r.pool.Get(bestID)
}

func (r *SmartRouter) nodeCooling(domainKey, nodeID string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if nodes := r.domainHealth[domainKey]; nodes != nil {
		if h := nodes[nodeID]; h != nil {
			return r.isCoolingHealth(h)
		}
	}
	return false
}

func (r *SmartRouter) isCoolingHealth(h *nodeHealth) bool {
	return h.Status == "cooldown" && !h.CooldownUntil.IsZero() && time.Now().Before(h.CooldownUntil)
}

func (r *SmartRouter) recordNodeSuccess(domainKey string, node PoolNode, latency time.Duration) {
	r.recordNodeSuccessMetrics(domainKey, node, latency, 0, 0)
}

func (r *SmartRouter) recordNodeSuccessMetrics(domainKey string, node PoolNode, latency time.Duration, speedMbps float64, downloadBytes int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	nodes := r.domainHealth[domainKey]
	if nodes == nil {
		nodes = make(map[string]*nodeHealth)
		r.domainHealth[domainKey] = nodes
	}
	h := nodes[node.ID]
	if h == nil {
		h = &nodeHealth{}
		nodes[node.ID] = h
	}
	now := time.Now()
	h.Status = "ok"
	h.CooldownUntil = time.Time{}
	h.LastError = ""
	h.FailCount = 0
	h.LastLatency = latency
	if speedMbps > 0 {
		h.LastSpeedMbps = speedMbps
	}
	if downloadBytes > 0 {
		h.DownloadBytes = downloadBytes
	}
	h.LastSuccessAt = now
	r.domainOwners[domainKey] = node.ID
	if r.nodeDomains[node.ID] == nil {
		r.nodeDomains[node.ID] = make(map[string]time.Time)
	}
	r.nodeDomains[node.ID][domainKey] = now
	r.cleanupBalanceLocked(now)
}

func (r *SmartRouter) appendSkipped(sessionID, domainKey string, node PoolNode, reason string) {
	r.updateTrace(sessionID, func(tr *DecisionTrace) {
		s := SkippedNode{NodeID: node.ID, NodeName: node.Name, Protocol: node.Protocol, Reason: reason}
		if nodes := r.domainHealth[domainKey]; nodes != nil {
			if h := nodes[node.ID]; h != nil {
				s.LastError = h.LastError
				if !h.CooldownUntil.IsZero() {
					cu := h.CooldownUntil
					s.CooldownUntil = &cu
				}
			}
		}
		tr.SkippedNodes = append(tr.SkippedNodes, s)
	})
}

func (r *SmartRouter) cleanupBalanceLocked(now time.Time) {
	window := r.cfg.LoadBalanceWindow
	if window <= 0 {
		window = 30 * time.Minute
	}
	cutoff := now.Add(-window)
	for nodeID, domains := range r.nodeDomains {
		for domain, seen := range domains {
			if seen.Before(cutoff) {
				delete(domains, domain)
				if r.domainOwners[domain] == nodeID {
					delete(r.domainOwners, domain)
				}
			}
		}
		if len(domains) == 0 {
			delete(r.nodeDomains, nodeID)
		}
	}
}

func (r *SmartRouter) recordNodeFailure(domainKey string, node PoolNode, err error) {
	r.recordNodeFailureWithPolicy(domainKey, node, err, true, "foreground")
}

func (r *SmartRouter) recordProbeNodeFailure(domainKey string, node PoolNode, err error) {
	r.recordNodeFailureWithPolicy(domainKey, node, err, false, "background_probe")
}

func (r *SmartRouter) recordNodeFailureWithPolicy(domainKey string, node PoolNode, err error, immediateCooldown bool, source string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	nodes := r.domainHealth[domainKey]
	if nodes == nil {
		nodes = make(map[string]*nodeHealth)
		r.domainHealth[domainKey] = nodes
	}
	h := nodes[node.ID]
	if h == nil {
		h = &nodeHealth{}
		nodes[node.ID] = h
	}
	now := time.Now()
	h.FailCount++
	h.LastError = err.Error()
	h.LastFailureAt = now
	shouldCooldown := immediateCooldown || h.FailCount >= backgroundProbeCooldownFailureThreshold
	if shouldCooldown {
		h.Status = "cooldown"
		h.CooldownUntil = now.Add(r.cfg.NodeCooldown)
		logger.Proxy().Printf("[router] node_cooldown source=%s domainKey=%s node=%s name=%q protocol=%s failCount=%d cooldownUntil=%s error=%v", source, domainKey, node.ID, node.Name, node.Protocol, h.FailCount, h.CooldownUntil.Format(time.RFC3339), err)
		return
	}
	h.Status = "failed"
	h.CooldownUntil = time.Time{}
	logger.Proxy().Printf("[router] node_probe_failed source=%s domainKey=%s node=%s name=%q protocol=%s failCount=%d threshold=%d error=%v", source, domainKey, node.ID, node.Name, node.Protocol, h.FailCount, backgroundProbeCooldownFailureThreshold, err)
}

func (r *SmartRouter) healthSnapshots(domainKey string) []NodeHealthSnapshot {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.healthSnapshotsLocked(domainKey)
}

func (r *SmartRouter) healthSnapshotsLocked(domainKey string) []NodeHealthSnapshot {
	var out []NodeHealthSnapshot
	nodes := r.domainHealth[domainKey]
	for _, node := range r.pool.All() {
		if node.ID == "direct" {
			continue
		}
		s := NodeHealthSnapshot{DomainKey: domainKey, NodeID: node.ID, NodeName: node.Name, Protocol: node.Protocol, Status: "unknown"}
		if h := nodes[node.ID]; h != nil {
			s.Status = h.Status
			if s.Status == "cooldown" && time.Now().After(h.CooldownUntil) {
				s.Status = "cooldown_expired"
			}
			if !h.CooldownUntil.IsZero() {
				cu := h.CooldownUntil
				s.CooldownUntil = &cu
			}
			s.LastError = h.LastError
			s.FailCount = h.FailCount
			s.LastLatencyMs = h.LastLatency.Milliseconds()
			s.LastSpeedMbps = h.LastSpeedMbps
			if !h.LastSuccessAt.IsZero() {
				t := h.LastSuccessAt
				s.LastSuccessAt = &t
			}
			if !h.LastFailureAt.IsZero() {
				t := h.LastFailureAt
				s.LastFailureAt = &t
			}
		}
		out = append(out, s)
	}
	return out
}

func (r *SmartRouter) maybeStartBackgroundProbe(sessionID, network, addr, domainKey string) {
	if !r.cfg.BackgroundProbeEnabled || r.pool.Count() == 0 {
		return
	}
	r.mu.Lock()
	if r.probeRunning[domainKey] {
		if r.probeSessions[domainKey] == nil {
			r.probeSessions[domainKey] = make(map[string]bool)
		}
		r.probeSessions[domainKey][sessionID] = true
		if tr := r.traces[sessionID]; tr != nil {
			tr.BackgroundProbe = cloneProbeTrace(r.probeTraces[domainKey])
			tr.DomainPolicy = r.healthSnapshotsLocked(domainKey)
			tr.DecisionSteps = append(tr.DecisionSteps, DecisionStep{At: time.Now(), Stage: "background_probe", Path: "probe", Status: "reused", Message: "reuse running background probe for same domain"})
			r.emitTraceLocked(sessionID)
		}
		r.mu.Unlock()
		return
	}
	if last := r.lastProbe[domainKey]; !last.IsZero() && time.Since(last) < r.cfg.DomainProbeCooldown {
		if tr := r.traces[sessionID]; tr != nil {
			probe := cloneProbeTrace(r.probeTraces[domainKey])
			if probe != nil {
				probe.Status = "cooldown"
				probe.UpdatedAt = time.Now()
				tr.BackgroundProbe = probe
			}
			tr.DomainPolicy = r.healthSnapshotsLocked(domainKey)
			tr.DecisionSteps = append(tr.DecisionSteps, DecisionStep{At: time.Now(), Stage: "background_probe", Path: "probe", Status: "cooldown", Message: fmt.Sprintf("reuse recent probe result; next probe after %s", r.cfg.DomainProbeCooldown-time.Since(last))})
			r.emitTraceLocked(sessionID)
		}
		r.mu.Unlock()
		return
	}
	r.probeRunning[domainKey] = true
	batchID := uuid.New().String()[:8]
	nodes := r.probeNodesLocked(domainKey)
	probe := &ProbeTrace{BatchID: batchID, Status: "running", NodeCount: len(nodes), StartedAt: time.Now(), UpdatedAt: time.Now(), Nodes: initialProbeNodeResults(nodes)}
	r.probeTraces[domainKey] = probe
	r.probeSessions[domainKey] = map[string]bool{sessionID: true}
	if tr := r.traces[sessionID]; tr != nil {
		tr.BackgroundProbe = cloneProbeTrace(probe)
		tr.DecisionSteps = append(tr.DecisionSteps, DecisionStep{At: time.Now(), Stage: "background_probe", Path: "probe", Status: "running", Message: fmt.Sprintf("started background probe for %d nodes", len(nodes))})
		r.emitTraceLocked(sessionID)
	}
	r.mu.Unlock()

	if len(nodes) == 0 {
		r.updateProbeTrace(domainKey, batchID, func(p *ProbeTrace) { p.Status = "empty" })
		r.mu.Lock()
		r.probeRunning[domainKey] = false
		delete(r.probeSessions, domainKey)
		r.mu.Unlock()
		return
	}
	go r.runBackgroundProbe(sessionID, batchID, network, addr, domainKey, nodes)
}

func initialProbeNodeResults(nodes []PoolNode) []ProbeNodeResult {
	out := make([]ProbeNodeResult, 0, len(nodes))
	for _, node := range nodes {
		out = append(out, ProbeNodeResult{NodeID: node.ID, NodeName: node.Name, Protocol: node.Protocol, Status: "pending"})
	}
	return out
}

func setProbeNodeResult(probe *ProbeTrace, node PoolNode, status string, latency time.Duration, speedMbps float64, downloadBytes int64, err error, startedAt, finishedAt time.Time) {
	result := ProbeNodeResult{
		NodeID:        node.ID,
		NodeName:      node.Name,
		Protocol:      node.Protocol,
		Status:        status,
		Latency:       latency,
		SpeedMbps:     speedMbps,
		DownloadBytes: downloadBytes,
	}
	if !startedAt.IsZero() {
		result.StartedAt = &startedAt
	}
	if !finishedAt.IsZero() {
		result.FinishedAt = &finishedAt
	}
	if err != nil {
		result.Error = err.Error()
	}
	for i := range probe.Nodes {
		if probe.Nodes[i].NodeID == node.ID {
			probe.Nodes[i] = result
			return
		}
	}
	probe.Nodes = append(probe.Nodes, result)
}

func (r *SmartRouter) updateProbeTrace(domainKey, batchID string, fn func(*ProbeTrace)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	probe := r.probeTraces[domainKey]
	if probe == nil || probe.BatchID != batchID {
		return
	}
	fn(probe)
	probe.UpdatedAt = time.Now()
	sessions := make([]string, 0, len(r.probeSessions[domainKey]))
	for sessionID := range r.probeSessions[domainKey] {
		sessions = append(sessions, sessionID)
	}
	for _, sessionID := range sessions {
		if tr := r.traces[sessionID]; tr != nil {
			tr.BackgroundProbe = cloneProbeTrace(probe)
			tr.DomainPolicy = r.healthSnapshotsLocked(domainKey)
			r.emitTraceLocked(sessionID)
		}
	}
}

type probeMeasurement struct {
	Latency       time.Duration
	SpeedMbps     float64
	DownloadBytes int64
	Err           error
}

func (r *SmartRouter) probeNodesLocked(domainKey string) []PoolNode {
	all := append([]PoolNode(nil), r.pool.All()...)
	nodes := make([]PoolNode, 0, len(all))
	now := time.Now()
	for _, node := range all {
		if node.ID == "" || node.ID == "direct" {
			continue
		}
		if healthByNode := r.domainHealth[domainKey]; healthByNode != nil {
			if h := healthByNode[node.ID]; h != nil && h.Status == "cooldown" && !h.CooldownUntil.IsZero() && now.Before(h.CooldownUntil) {
				continue
			}
		}
		nodes = append(nodes, node)
	}
	if r.cfg.BackgroundProbeAllNodes {
		return nodes
	}
	limit := r.cfg.QuickProbeCount
	if limit <= 0 || limit >= len(nodes) {
		return nodes
	}
	return append([]PoolNode(nil), nodes[:limit]...)
}

func (r *SmartRouter) runBackgroundProbe(sessionID, batchID, network, addr, domainKey string, nodes []PoolNode) {
	concurrency := cap(r.probeSem)
	if concurrency <= 0 {
		concurrency = probeConcurrency(r.cfg)
		r.probeSem = make(chan struct{}, concurrency)
	}

	domainConcurrency := domainProbeConcurrency(r.cfg)
	domainSem := make(chan struct{}, domainConcurrency)

	logger.Proxy().Printf("[router] background_probe_start session=%s batch=%s domainKey=%s target=%s nodes=%d global_concurrency=%d domain_concurrency=%d", sessionID, batchID, domainKey, addr, len(nodes), concurrency, domainConcurrency)

	var wg sync.WaitGroup
	var bestMu sync.Mutex
	var bestNode PoolNode
	var bestMeasurement probeMeasurement
	completed := 0
	failed := 0
	lastErr := ""

	for _, node := range nodes {
		node := node
		wg.Add(1)
		go func() {
			defer wg.Done()
			domainSem <- struct{}{}
			defer func() { <-domainSem }()
			r.probeSem <- struct{}{}
			defer func() { <-r.probeSem }()

			startedAt := time.Now()
			r.updateProbeTrace(domainKey, batchID, func(p *ProbeTrace) {
				setProbeNodeResult(p, node, "running", 0, 0, 0, nil, startedAt, time.Time{})
				sortProbeNodes(p.Nodes)
			})

			measurement := r.probeNode(node, network, addr)
			finishedAt := time.Now()
			if measurement.Latency <= 0 {
				measurement.Latency = finishedAt.Sub(startedAt)
			}

			bestMu.Lock()
			completed++
			if measurement.Err != nil {
				failed++
				lastErr = measurement.Err.Error()
				currentCompleted := completed
				currentFailed := failed
				currentLastErr := lastErr
				bestMu.Unlock()
				r.recordProbeNodeFailure(domainKey, node, measurement.Err)
				r.updateProbeTrace(domainKey, batchID, func(p *ProbeTrace) {
					p.CompletedCount = currentCompleted
					p.FailedCount = currentFailed
					p.LastError = currentLastErr
					setProbeNodeResult(p, node, "failed", measurement.Latency, 0, measurement.DownloadBytes, measurement.Err, startedAt, finishedAt)
					sortProbeNodes(p.Nodes)
				})
				logger.Proxy().Printf("[router] background_probe_node_failed session=%s batch=%s domainKey=%s node=%s name=%q protocol=%s latency=%s error=%v", sessionID, batchID, domainKey, node.ID, node.Name, node.Protocol, measurement.Latency, measurement.Err)
				return
			}

			if betterProbeCandidate(measurement, bestMeasurement, bestNode.ID == "", r.cfg.SpeedProbeMinBytes) {
				bestNode = node
				bestMeasurement = measurement
			}
			currentBestNode := bestNode
			currentBestMeasurement := bestMeasurement
			currentCompleted := completed
			currentFailed := failed
			bestMu.Unlock()

			r.recordNodeSuccessMetrics(domainKey, node, measurement.Latency, measurement.SpeedMbps, measurement.DownloadBytes)
			r.updateProbeTrace(domainKey, batchID, func(p *ProbeTrace) {
				p.CompletedCount = currentCompleted
				p.FailedCount = currentFailed
				p.BestNode = currentBestNode.ID
				p.BestName = currentBestNode.Name
				p.BestLatency = currentBestMeasurement.Latency
				p.BestSpeedMbps = currentBestMeasurement.SpeedMbps
				setProbeNodeResult(p, node, "success", measurement.Latency, measurement.SpeedMbps, measurement.DownloadBytes, nil, startedAt, finishedAt)
				sortProbeNodes(p.Nodes)
			})
			logger.Proxy().Printf("[router] background_probe_node_success session=%s batch=%s domainKey=%s node=%s name=%q protocol=%s latency=%s speed_mbps=%.2f bytes=%d", sessionID, batchID, domainKey, node.ID, node.Name, node.Protocol, measurement.Latency, measurement.SpeedMbps, measurement.DownloadBytes)
		}()
	}
	wg.Wait()

	bestMu.Lock()
	finalBestNode := bestNode
	finalBestMeasurement := bestMeasurement
	finalCompleted := completed
	finalFailed := failed
	finalLastErr := lastErr
	bestMu.Unlock()

	r.updateProbeTrace(domainKey, batchID, func(p *ProbeTrace) {
		p.CompletedCount = finalCompleted
		p.FailedCount = finalFailed
		p.LastError = finalLastErr
		if finalBestNode.ID != "" {
			p.Status = "completed"
			p.BestNode = finalBestNode.ID
			p.BestName = finalBestNode.Name
			p.BestLatency = finalBestMeasurement.Latency
			p.BestSpeedMbps = finalBestMeasurement.SpeedMbps
		} else {
			p.Status = "failed"
		}
		sortProbeNodes(p.Nodes)
	})

	r.mu.Lock()
	if finalBestNode.ID != "" {
		r.cache.Set(domainKey, finalBestNode.ID, finalBestNode.Name, finalBestMeasurement.Latency, finalBestMeasurement.SpeedMbps)
		r.lastProbe[domainKey] = time.Now()
	}
	r.probeRunning[domainKey] = false
	delete(r.probeSessions, domainKey)
	r.mu.Unlock()

	if finalBestNode.ID != "" {
		logger.Proxy().Printf("[router] background_probe_completed session=%s batch=%s domainKey=%s best=%s name=%q latency=%s speed_mbps=%.2f bytes=%d completed=%d failed=%d", sessionID, batchID, domainKey, finalBestNode.ID, finalBestNode.Name, finalBestMeasurement.Latency, finalBestMeasurement.SpeedMbps, finalBestMeasurement.DownloadBytes, finalCompleted, finalFailed)
	} else {
		logger.Proxy().Printf("[router] background_probe_failed session=%s batch=%s domainKey=%s completed=%d failed=%d last_error=%q", sessionID, batchID, domainKey, finalCompleted, finalFailed, finalLastErr)
	}
}

func betterProbeCandidate(candidate, best probeMeasurement, bestEmpty bool, minBytes int64) bool {
	if candidate.Err != nil {
		return false
	}
	if bestEmpty || best.Err != nil {
		return true
	}
	if minBytes <= 0 {
		minBytes = 50 * 1024
	}
	candidateHasSpeed := candidate.DownloadBytes >= minBytes && candidate.SpeedMbps > 0
	bestHasSpeed := best.DownloadBytes >= minBytes && best.SpeedMbps > 0
	if candidateHasSpeed || bestHasSpeed {
		if candidateHasSpeed != bestHasSpeed {
			return candidateHasSpeed
		}
		if candidate.SpeedMbps != best.SpeedMbps {
			return candidate.SpeedMbps > best.SpeedMbps
		}
	}
	if best.Latency <= 0 {
		return true
	}
	return candidate.Latency > 0 && candidate.Latency < best.Latency
}

func sortProbeNodes(nodes []ProbeNodeResult) {
	statusRank := func(s string) int {
		switch s {
		case "success":
			return 0
		case "running":
			return 1
		case "pending":
			return 2
		default:
			return 3
		}
	}
	sort.SliceStable(nodes, func(i, j int) bool {
		ri, rj := statusRank(nodes[i].Status), statusRank(nodes[j].Status)
		if ri != rj {
			return ri < rj
		}
		if nodes[i].Latency != nodes[j].Latency {
			if nodes[i].Latency == 0 {
				return false
			}
			if nodes[j].Latency == 0 {
				return true
			}
			return nodes[i].Latency < nodes[j].Latency
		}
		if nodes[i].SpeedMbps != nodes[j].SpeedMbps {
			return nodes[i].SpeedMbps > nodes[j].SpeedMbps
		}
		return nodes[i].NodeName < nodes[j].NodeName
	})
}

func (r *SmartRouter) probeNode(node PoolNode, network, addr string) probeMeasurement {
	serverName, ok := tlsProbeTarget(network, addr)
	if ok {
		return probeTLSDownload(node.Dialer, network, addr, serverName, 8*time.Second)
	}
	start := time.Now()
	conn, err := dialWithTimeout(node.Dialer, network, addr, 6*time.Second)
	lat := time.Since(start)
	if err != nil {
		return probeMeasurement{Latency: lat, Err: err}
	}
	_ = conn.Close()
	return probeMeasurement{Latency: lat}
}

// GetTrace returns a single route decision trace.
func (r *SmartRouter) GetTrace(sessionID string) (DecisionTrace, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	tr := r.traces[sessionID]
	if tr == nil {
		return DecisionTrace{}, false
	}
	return cloneTrace(tr), true
}

// Traces returns recent route decision traces.
func (r *SmartRouter) Traces() []DecisionTrace {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]DecisionTrace, 0, len(r.traces))
	for _, tr := range r.traces {
		out = append(out, cloneTrace(tr))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].StartedAt.After(out[j].StartedAt) })
	if len(out) > 200 {
		out = out[:200]
	}
	return out
}

// Health returns a snapshot of domain-scoped node health.
func (r *SmartRouter) Health(domainKey string) []NodeHealthSnapshot {
	if domainKey != "" {
		return r.healthSnapshots(NormalizeDomain(domainKey))
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []NodeHealthSnapshot
	keys := make([]string, 0, len(r.domainHealth))
	for k := range r.domainHealth {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		out = append(out, r.healthSnapshotsLocked(k)...)
	}
	return out
}

// RouteStep records one routing attempt. Kept for compatibility with older UI code.
type RouteStep struct {
	Node     string
	NodeName string
	Success  bool
	Error    string
}

func (r *SmartRouter) GetLastNode() (id, name string) { return "", "" }
func (r *SmartRouter) GetRouteLog() []RouteStep       { return nil }

// contextDialer is implemented by dialers that can honor caller cancellation.
type contextDialer interface {
	DialContext(ctx context.Context, network, addr string) (net.Conn, error)
}

// dialWithTimeout wraps a dialer call with a timeout.
func dialWithTimeout(d Dialer, network, addr string, timeout time.Duration) (net.Conn, error) {
	type result struct {
		conn net.Conn
		err  error
	}
	ch := make(chan result, 1)
	go func() {
		var conn net.Conn
		var err error
		if cd, ok := d.(contextDialer); ok {
			conn, err = cd.DialContext(context.Background(), network, addr)
		} else {
			conn, err = d.Dial(network, addr)
		}
		ch <- result{conn, err}
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case r := <-ch:
		return r.conn, r.err
	case <-timer.C:
		go func() {
			r := <-ch
			if r.conn != nil {
				_ = r.conn.Close()
			}
		}()
		return nil, fmt.Errorf("dial timeout after %v", timeout)
	}
}

func tlsProbeTarget(network, addr string) (string, bool) {
	if network != "tcp" {
		return "", false
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil || port != "443" {
		return "", false
	}
	if ip := net.ParseIP(host); ip != nil {
		return "", false
	}
	if isPrivateHost(host) {
		return "", false
	}
	return host, true
}

func probeTLS(d Dialer, network, addr, serverName string, timeout time.Duration) error {
	return probeTLSDownload(d, network, addr, serverName, timeout).Err
}

func probeTLSDownload(d Dialer, network, addr, serverName string, timeout time.Duration) probeMeasurement {
	start := time.Now()
	conn, err := dialWithTimeout(d, network, addr, timeout)
	if err != nil {
		return probeMeasurement{Latency: time.Since(start), Err: fmt.Errorf("tls probe dial: %w", err)}
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))
	defer conn.SetDeadline(time.Time{})
	tlsConn := tls.Client(conn, &tls.Config{ServerName: serverName, InsecureSkipVerify: true, NextProtos: []string{"http/1.1"}}) //nolint:gosec -- diagnostic route probe only
	if err := tlsConn.Handshake(); err != nil {
		return probeMeasurement{Latency: time.Since(start), Err: fmt.Errorf("tls probe handshake: %w", err)}
	}
	request := fmt.Sprintf("GET / HTTP/1.1\r\nHost: %s\r\nUser-Agent: pp-proxy-probe/1.0\r\nAccept: */*\r\nConnection: close\r\n\r\n", serverName)
	if _, err := tlsConn.Write([]byte(request)); err != nil {
		return probeMeasurement{Latency: time.Since(start), Err: fmt.Errorf("tls probe request: %w", err)}
	}
	buf := make([]byte, 16*1024)
	var downloaded int64
	firstByteAt := time.Time{}
	deadline := time.Now().Add(timeout)
	maxBytes := int64(128 * 1024)
	for downloaded < maxBytes && time.Now().Before(deadline) {
		n, readErr := tlsConn.Read(buf)
		if n > 0 {
			if firstByteAt.IsZero() {
				firstByteAt = time.Now()
			}
			downloaded += int64(n)
		}
		if readErr != nil {
			break
		}
	}
	lat := time.Since(start)
	if downloaded <= 0 {
		return probeMeasurement{Latency: lat, Err: fmt.Errorf("tls probe no response data")}
	}
	elapsed := time.Since(start)
	if !firstByteAt.IsZero() {
		elapsed = time.Since(firstByteAt)
		if elapsed <= 0 {
			elapsed = time.Since(start)
		}
	}
	return probeMeasurement{Latency: lat, SpeedMbps: mbps(downloaded, elapsed), DownloadBytes: downloaded}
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

// LoadOverrides loads route overrides from config dir.
func (r *SmartRouter) LoadOverrides() {
	routesPath, err := config.FilePath("routes.json")
	if err != nil {
		return
	}
	data, err := os.ReadFile(routesPath)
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
		r.overrides[NormalizeDomain(o.Domain)] = o.Node
		r.overrides[o.Domain] = o.Node
	}
}

func (r *SmartRouter) SetOverride(domain, nodeID string) {
	r.overrides[NormalizeDomain(domain)] = nodeID
}

func (r *SmartRouter) overrideNode(domain string) string {
	if r.overrides == nil {
		return ""
	}
	return r.overrides[domain]
}
