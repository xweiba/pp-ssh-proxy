package proxy

import (
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// RouteAttempt records a single routing try.
type RouteAttempt struct {
	Node      string        `json:"node"`      // "direct" | "proxy:id"
	NodeName  string        `json:"nodeName"`
	Latency   time.Duration `json:"latency"`
	Success   bool          `json:"success"`
	Timestamp time.Time     `json:"timestamp"`
}

// ConnectionRecord tracks a single proxied connection.
type ConnectionRecord struct {
	ID            string         `json:"id"`
	Target        string         `json:"target"`
	Domain        string         `json:"domain"`
	Timestamp     time.Time      `json:"timestamp"`
	CurrentNode   string         `json:"currentNode"`
	CurrentName   string         `json:"currentNodeName"`
	Latency       time.Duration  `json:"latency"`
	BytesIn       int64          `json:"bytesIn"`
	BytesOut      int64          `json:"bytesOut"`
	SpeedIn       float64        `json:"speedIn"`  // Mbps
	SpeedOut      float64        `json:"speedOut"`
	Status        string         `json:"status"`   // "active" | "closed"
	SmartRouting  bool           `json:"smartRouting"`
	NextBestNode  string         `json:"nextBestNode"`
	NextBestName  string         `json:"nextBestNodeName"`
	NextBestLate  time.Duration  `json:"nextBestLatency"`
	NextBestSpeed float64        `json:"nextBestSpeed"`
	RouteHistory  []RouteAttempt `json:"routeHistory"`
}

// ConnTracker tracks proxied connections in memory (30s rolling window).
type ConnTracker struct {
	mu     sync.RWMutex
	active map[string]*ConnectionRecord // active connections
	recent []ConnectionRecord           // ring buffer of recent (30s)
	maxRecent int
}

var globalTracker = &ConnTracker{
	active:    make(map[string]*ConnectionRecord),
	recent:    make([]ConnectionRecord, 0, 256),
	maxRecent: 256,
}

// GetTracker returns the global connection tracker.
func GetTracker() *ConnTracker { return globalTracker }

// Begin creates a new connection record and returns its ID.
func (t *ConnTracker) Begin(target, currentNode, currentNodeName string, smartRouting bool) string {
	id := uuid.New().String()[:8]
	domain := target
	if idx := strings.LastIndex(domain, ":"); idx >= 0 {
		domain = domain[:idx]
	}
	rec := &ConnectionRecord{
		ID:           id,
		Target:       target,
		Domain:       domain,
		Timestamp:    time.Now(),
		CurrentNode:  currentNode,
		CurrentName:  currentNodeName,
		Status:       "active",
		SmartRouting: smartRouting,
	}

	t.mu.Lock()
	t.active[id] = rec
	t.mu.Unlock()

	// Start a goroutine to track speed
	go func() {
		ticker := time.NewTicker(3 * time.Second)
		defer ticker.Stop()
		deadline := time.Now().Add(5 * time.Minute) // max connection lifetime
		for range ticker.C {
			t.mu.RLock()
			r, ok := t.active[id]
			t.mu.RUnlock()
			if !ok || time.Now().After(deadline) {
				return
			}
			// Calculate speed every 3s
			elapsed := time.Since(r.Timestamp).Seconds()
			if elapsed > 0.5 {
				t.mu.Lock()
				r.SpeedIn = float64(r.BytesIn) * 8 / elapsed / 1_000_000
				r.SpeedOut = float64(r.BytesOut) * 8 / elapsed / 1_000_000
				t.mu.Unlock()
			}
		}
	}()

	return id
}

// UpdateBytes adds transferred bytes to the connection.
func (t *ConnTracker) UpdateBytes(id string, in, out int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if r, ok := t.active[id]; ok {
		r.BytesIn += in
		r.BytesOut += out
	}
}

// End marks a connection as closed and moves it to recent history.
func (t *ConnTracker) End(id string, latency time.Duration) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if r, ok := t.active[id]; ok {
		r.Status = "closed"
		r.Latency = latency
		// Add to recent ring buffer
		t.recent = append(t.recent, *r)
		if len(t.recent) > t.maxRecent {
			t.recent = t.recent[len(t.recent)-t.maxRecent:]
		}
	}
	// Clean old entries (>30s)
	cutoff := time.Now().Add(-30 * time.Second)
	filtered := t.recent[:0]
	for _, r := range t.recent {
		if r.Timestamp.After(cutoff) {
			filtered = append(filtered, r)
		}
	}
	t.recent = filtered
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
		if len(r.RouteHistory) > 20 {
			r.RouteHistory = r.RouteHistory[len(r.RouteHistory)-20:]
		}
	}
}

// All returns all active + recent connections.
func (t *ConnTracker) All() []ConnectionRecord {
	t.mu.RLock()
	defer t.mu.RUnlock()

	var all []ConnectionRecord
	for _, r := range t.active {
		all = append(all, *r)
	}
	all = append(all, t.recent...)
	return all
}

// Active returns active connections only.
func (t *ConnTracker) Active() []ConnectionRecord {
	t.mu.RLock()
	defer t.mu.RUnlock()
	var act []ConnectionRecord
	for _, r := range t.active {
		act = append(act, *r)
	}
	return act
}

// Get returns a single connection record by ID.
func (t *ConnTracker) Get(id string) *ConnectionRecord {
	t.mu.RLock()
	defer t.mu.RUnlock()
	if r, ok := t.active[id]; ok {
		copy := *r
		return &copy
	}
	for i := len(t.recent) - 1; i >= 0; i-- {
		if t.recent[i].ID == id {
			copy := t.recent[i]
			return &copy
		}
	}
	return nil
}
