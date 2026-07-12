package proxy

import (
	"net"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"ssh-proxy/internal/router"
)

// RouteAttempt records a single routing try.
type RouteAttempt struct {
	Node      string        `json:"node"` // "direct" | "proxy:id"
	NodeName  string        `json:"nodeName"`
	Latency   time.Duration `json:"latency"`
	Success   bool          `json:"success"`
	Timestamp time.Time     `json:"timestamp"`
}

// TrafficSample is a rolling point used by the overview traffic chart.
type TrafficSample struct {
	Timestamp   time.Time `json:"timestamp"`
	BytesIn     int64     `json:"bytesIn"`
	BytesOut    int64     `json:"bytesOut"`
	SpeedIn     float64   `json:"speedIn"`  // Mbps, download from remote to browser
	SpeedOut    float64   `json:"speedOut"` // Mbps, upload from browser to remote
	ActiveConns int       `json:"activeConns"`
}

// ConnectionRecord tracks a single proxied connection.
type ConnectionRecord struct {
	ID            string                `json:"id"`
	Target        string                `json:"target"`
	Domain        string                `json:"domain"`
	DomainKey     string                `json:"domainKey"`
	Timestamp     time.Time             `json:"timestamp"`
	CurrentNode   string                `json:"currentNode"`
	CurrentName   string                `json:"currentNodeName"`
	Latency       time.Duration         `json:"latency"`
	Duration      time.Duration         `json:"duration"`
	BytesIn       int64                 `json:"bytesIn"`
	BytesOut      int64                 `json:"bytesOut"`
	SpeedIn       float64               `json:"speedIn"`  // live Mbps, remote -> browser
	SpeedOut      float64               `json:"speedOut"` // live Mbps, browser -> remote
	AvgSpeedIn    float64               `json:"avgSpeedIn"`
	AvgSpeedOut   float64               `json:"avgSpeedOut"`
	HTTPStatus    int                   `json:"httpStatus,omitempty"`
	DataStatus    string                `json:"dataStatus"` // "pending" | "success" | "http_error" | "no_data"
	Success       bool                  `json:"success"`
	Status        string                `json:"status"` // "active" | "closed"
	SmartRouting  bool                  `json:"smartRouting"`
	NextBestNode  string                `json:"nextBestNode"`
	NextBestName  string                `json:"nextBestNodeName"`
	NextBestLate  time.Duration         `json:"nextBestLatency"`
	NextBestSpeed float64               `json:"nextBestSpeed"`
	RouteHistory  []RouteAttempt        `json:"routeHistory"`
	RouteTrace    *router.DecisionTrace `json:"routeTrace,omitempty"`

	lastSpeedAt   time.Time `json:"-"`
	lastSpeedIn   int64     `json:"-"`
	lastSpeedOut  int64     `json:"-"`
	lastSampleAt  time.Time `json:"-"`
	lastSampleIn  int64     `json:"-"`
	lastSampleOut int64     `json:"-"`
}

// ConnTracker tracks proxied connections in memory (24h / bounded rolling history).
type ConnTracker struct {
	mu        sync.RWMutex
	active    map[string]*ConnectionRecord // active connections
	recent    []ConnectionRecord           // ring buffer of recent closed connections
	maxRecent int
	samples   []TrafficSample
	maxSample int
}

var globalTracker = &ConnTracker{
	active:    make(map[string]*ConnectionRecord),
	recent:    make([]ConnectionRecord, 0, 2000),
	maxRecent: 2000,
	samples:   make([]TrafficSample, 0, 300),
	maxSample: 300,
}

// GetTracker returns the global connection tracker.
func GetTracker() *ConnTracker { return globalTracker }

// Begin creates a new connection record and returns its ID.
func (t *ConnTracker) Begin(target, currentNode, currentNodeName string, smartRouting bool) string {
	return t.BeginWithID(uuid.New().String()[:8], target, currentNode, currentNodeName, smartRouting)
}

// BeginWithID creates a new connection record with a caller-provided session ID.
func (t *ConnTracker) BeginWithID(id, target, currentNode, currentNodeName string, smartRouting bool) string {
	if id == "" {
		id = uuid.New().String()[:8]
	}
	domain := target
	if host, _, err := net.SplitHostPort(target); err == nil {
		domain = host
	} else if idx := strings.LastIndex(domain, ":"); idx >= 0 {
		domain = domain[:idx]
	}
	now := time.Now()
	rec := &ConnectionRecord{
		ID:           id,
		Target:       target,
		Domain:       domain,
		DomainKey:    router.NormalizeDomain(domain),
		Timestamp:    now,
		CurrentNode:  currentNode,
		CurrentName:  currentNodeName,
		DataStatus:   "pending",
		Status:       "active",
		SmartRouting: smartRouting,
		lastSpeedAt:  now,
		lastSampleAt: now,
	}

	t.mu.Lock()
	t.active[id] = rec
	t.mu.Unlock()
	return id
}

// SetCurrentRoute updates the selected route shown in connection lists.
func (t *ConnTracker) SetCurrentRoute(id, nodeID, nodeName string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if r, ok := t.active[id]; ok {
		r.CurrentNode = nodeID
		r.CurrentName = nodeName
	}
}

// SetHTTPStatus records a plaintext HTTP response status when the proxy can see it.
// HTTPS CONNECT/SOCKS tunnels do not expose inner HTTP status without MITM or a browser extension.
func (t *ConnTracker) SetHTTPStatus(id string, status int) {
	if status <= 0 {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if r, ok := t.active[id]; ok {
		r.HTTPStatus = status
		t.updateDerivedLocked(r, time.Now())
	}
}

// SetRouteTrace stores the full router decision trace and keeps summary fields in sync.
func (t *ConnTracker) SetRouteTrace(id string, trace router.DecisionTrace) {
	t.mu.Lock()
	defer t.mu.Unlock()
	r, ok := t.active[id]
	if !ok {
		for i := len(t.recent) - 1; i >= 0; i-- {
			if t.recent[i].ID == id {
				r = &t.recent[i]
				ok = true
				break
			}
		}
		if !ok {
			return
		}
	}
	tr := trace
	if tr.DecisionSteps == nil {
		tr.DecisionSteps = []router.DecisionStep{}
	}
	if tr.SkippedNodes == nil {
		tr.SkippedNodes = []router.SkippedNode{}
	}
	if tr.DomainPolicy == nil {
		tr.DomainPolicy = []router.NodeHealthSnapshot{}
	}
	r.RouteTrace = &tr
	if tr.DomainKey != "" {
		r.DomainKey = tr.DomainKey
	}
	if tr.SelectedNode != "" || tr.SelectedName != "" {
		r.CurrentNode = tr.SelectedNode
		r.CurrentName = tr.SelectedName
	}
	if tr.ProxyResult != nil && tr.ProxyResult.Status == "success" && tr.ProxyResult.NodeID != "" {
		r.CurrentNode = tr.ProxyResult.NodeID
		r.CurrentName = tr.ProxyResult.NodeName
	}
	if tr.FinalPath == "direct" {
		r.CurrentNode = "direct"
		r.CurrentName = "直连"
	}
	if tr.BackgroundProbe != nil && tr.BackgroundProbe.BestNode != "" {
		r.NextBestNode = tr.BackgroundProbe.BestNode
		r.NextBestName = tr.BackgroundProbe.BestName
		r.NextBestLate = tr.BackgroundProbe.BestLatency
	}
	for _, step := range tr.DecisionSteps {
		if step.NodeID == "" && step.Path != "direct" {
			continue
		}
		exists := false
		for _, old := range r.RouteHistory {
			if old.Timestamp.Equal(step.At) && old.Node == step.NodeID && old.NodeName == step.NodeName {
				exists = true
				break
			}
		}
		if exists {
			continue
		}
		node := step.NodeID
		name := step.NodeName
		if node == "" && step.Path == "direct" {
			node = "direct"
			name = "直连"
		}
		r.RouteHistory = append(r.RouteHistory, RouteAttempt{Node: node, NodeName: name, Success: step.Status != "failed" && step.Status != "timeout", Timestamp: step.At})
	}
	if len(r.RouteHistory) > 40 {
		r.RouteHistory = r.RouteHistory[len(r.RouteHistory)-40:]
	}
}

// UpdateBytes adds transferred bytes to the connection and computes live speeds.
func (t *ConnTracker) UpdateBytes(id string, in, out int64) {
	if in == 0 && out == 0 {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if r, ok := t.active[id]; ok {
		r.BytesIn += in
		r.BytesOut += out
		now := time.Now()
		elapsed := now.Sub(r.lastSpeedAt).Seconds()
		if elapsed >= 0.2 {
			r.SpeedIn = float64(r.BytesIn-r.lastSpeedIn) * 8 / elapsed / 1_000_000
			r.SpeedOut = float64(r.BytesOut-r.lastSpeedOut) * 8 / elapsed / 1_000_000
			r.lastSpeedAt = now
			r.lastSpeedIn = r.BytesIn
			r.lastSpeedOut = r.BytesOut
		}
		if now.Sub(r.lastSampleAt) >= time.Second {
			t.appendSampleLocked(now)
			r.lastSampleAt = now
			r.lastSampleIn = r.BytesIn
			r.lastSampleOut = r.BytesOut
		}
		t.updateDerivedLocked(r, now)
	}
}

func (t *ConnTracker) appendSampleLocked(now time.Time) {
	var bytesIn, bytesOut int64
	var speedIn, speedOut float64
	for _, r := range t.active {
		bytesIn += r.BytesIn
		bytesOut += r.BytesOut
		speedIn += r.SpeedIn
		speedOut += r.SpeedOut
	}
	t.samples = append(t.samples, TrafficSample{Timestamp: now, BytesIn: bytesIn, BytesOut: bytesOut, SpeedIn: speedIn, SpeedOut: speedOut, ActiveConns: len(t.active)})
	if len(t.samples) > t.maxSample {
		t.samples = t.samples[len(t.samples)-t.maxSample:]
	}
}

// End marks a connection as closed and moves it to recent history.
func (t *ConnTracker) End(id string, latency time.Duration) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if r, ok := t.active[id]; ok {
		r.Status = "closed"
		r.Latency = latency
		t.updateDerivedLocked(r, time.Now())
		// Add to recent ring buffer
		t.recent = append(t.recent, *r)
		if len(t.recent) > t.maxRecent {
			t.recent = t.recent[len(t.recent)-t.maxRecent:]
		}
		delete(t.active, id)
	}
	// Clean old entries (>24h)
	cutoff := time.Now().Add(-24 * time.Hour)
	filtered := t.recent[:0]
	for _, r := range t.recent {
		if r.Timestamp.After(cutoff) {
			filtered = append(filtered, r)
		}
	}
	t.recent = filtered
	t.appendSampleLocked(time.Now())
}

// SetNextBest records the async-calculated best node.
func (t *ConnTracker) SetNextBest(id, nodeID, nodeName string, latency time.Duration, speed float64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if r, ok := t.active[id]; ok {
		r.NextBestNode = nodeID
		r.NextBestName = nodeName
		r.NextBestLate = latency
		r.NextBestSpeed = speed
	}
}

// AddAttempt records a route attempt in the history.
func (t *ConnTracker) AddAttempt(id, node, nodeName string, latency time.Duration, success bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if r, ok := t.active[id]; ok {
		r.RouteHistory = append(r.RouteHistory, RouteAttempt{
			Node:      node,
			NodeName:  nodeName,
			Latency:   latency,
			Success:   success,
			Timestamp: time.Now(),
		})
		if len(r.RouteHistory) > 40 {
			r.RouteHistory = r.RouteHistory[len(r.RouteHistory)-40:]
		}
	}
}

// All returns all active + recent connections.
func (t *ConnTracker) All() []ConnectionRecord {
	t.mu.RLock()
	defer t.mu.RUnlock()

	now := time.Now()
	all := make([]ConnectionRecord, 0, len(t.active)+len(t.recent))
	for _, r := range t.active {
		all = append(all, t.snapshotLocked(r, now))
	}
	for i := range t.recent {
		rec := t.recent[i]
		all = append(all, t.snapshotLocked(&rec, now))
	}
	sort.Slice(all, func(i, j int) bool { return all[i].Timestamp.After(all[j].Timestamp) })
	return all
}

// Active returns active connections only.
func (t *ConnTracker) Active() []ConnectionRecord {
	t.mu.RLock()
	defer t.mu.RUnlock()
	now := time.Now()
	act := make([]ConnectionRecord, 0, len(t.active))
	for _, r := range t.active {
		act = append(act, t.snapshotLocked(r, now))
	}
	return act
}

// Get returns a single connection record by ID.
func (t *ConnTracker) Get(id string) *ConnectionRecord {
	t.mu.RLock()
	defer t.mu.RUnlock()
	now := time.Now()
	if r, ok := t.active[id]; ok {
		copy := t.snapshotLocked(r, now)
		return &copy
	}
	for i := len(t.recent) - 1; i >= 0; i-- {
		if t.recent[i].ID == id {
			copy := t.snapshotLocked(&t.recent[i], now)
			return &copy
		}
	}
	return nil
}

func (t *ConnTracker) snapshotLocked(r *ConnectionRecord, now time.Time) ConnectionRecord {
	copy := *r
	t.updateDerivedLocked(&copy, now)
	return copy
}

func (t *ConnTracker) updateDerivedLocked(r *ConnectionRecord, now time.Time) {
	if r == nil {
		return
	}
	if now.Before(r.Timestamp) {
		now = r.Timestamp
	}
	if !(r.Status == "closed" && r.Duration > 0) {
		r.Duration = now.Sub(r.Timestamp)
	}
	seconds := r.Duration.Seconds()
	if seconds > 0 {
		r.AvgSpeedIn = float64(r.BytesIn) * 8 / seconds / 1_000_000
		r.AvgSpeedOut = float64(r.BytesOut) * 8 / seconds / 1_000_000
	}

	switch {
	case r.HTTPStatus >= 400:
		r.DataStatus = "http_error"
		r.Success = false
	case r.BytesIn > 0:
		r.DataStatus = "success"
		r.Success = true
	case r.Status == "closed":
		r.DataStatus = "no_data"
		r.Success = false
	default:
		r.DataStatus = "pending"
		r.Success = false
	}
}

// TrafficSamples returns recent aggregate traffic samples.
func (t *ConnTracker) TrafficSamples() []TrafficSample {
	t.mu.RLock()
	defer t.mu.RUnlock()
	out := make([]TrafficSample, len(t.samples))
	copy(out, t.samples)
	return out
}
