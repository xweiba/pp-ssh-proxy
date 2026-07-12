package router

import (
	"context"
	"errors"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

type blockingContextDialer struct {
	called chan struct{}
}

func (d *blockingContextDialer) Dial(network, addr string) (net.Conn, error) {
	return nil, errors.New("Dial should not be used when DialContext is available")
}

func (d *blockingContextDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	close(d.called)
	select {}
}

func TestDialWithTimeoutUsesContextAwareDialer(t *testing.T) {
	d := &blockingContextDialer{called: make(chan struct{})}
	start := time.Now()
	_, err := dialWithTimeout(d, "tcp", "example.com:443", 25*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "dial timeout") {
		t.Fatalf("expected dial timeout error, got %v", err)
	}
	if time.Since(start) > time.Second {
		t.Fatalf("dialWithTimeout did not honor timeout promptly")
	}
	select {
	case <-d.called:
	default:
		t.Fatalf("DialContext was not called")
	}
}

func TestTLSProbeTargetOnlyHTTPSHostnames(t *testing.T) {
	if host, ok := tlsProbeTarget("tcp", "www.youtube.com:443"); !ok || host != "www.youtube.com" {
		t.Fatalf("expected HTTPS hostname target, got host=%q ok=%v", host, ok)
	}
	for _, tc := range []struct {
		network string
		addr    string
	}{
		{"udp", "www.youtube.com:443"},
		{"tcp", "www.youtube.com:80"},
		{"tcp", "127.0.0.1:443"},
		{"tcp", "bad-address"},
	} {
		if host, ok := tlsProbeTarget(tc.network, tc.addr); ok {
			t.Fatalf("unexpected probe target for %#v: %q", tc, host)
		}
	}
}

func TestProbeTLSRejectsPlainTCP(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = conn.Write([]byte("not tls"))
	}()

	err = probeTLS(&DirectDialer{}, "tcp", ln.Addr().String(), "example.com", time.Second)
	if err == nil || !strings.Contains(err.Error(), "tls probe handshake") {
		t.Fatalf("expected TLS probe handshake failure, got %v", err)
	}
}

func TestBackgroundProbeFailureRequiresRepeatBeforeCooldown(t *testing.T) {
	cfg := DefaultConfig()
	cfg.NodeCooldown = time.Hour
	r := NewSmartRouter(cfg)
	node := PoolNode{ID: "n1", Name: "node 1", Protocol: "vless", Dialer: &DirectDialer{}}
	r.pool.Add(node)

	r.recordProbeNodeFailure("youtube.com", node, errors.New("probe failed once"))
	snap := r.healthSnapshots("youtube.com")
	if len(snap) != 1 {
		t.Fatalf("expected one health snapshot, got %d", len(snap))
	}
	if snap[0].Status != "failed" || snap[0].CooldownUntil != nil || snap[0].FailCount != 1 {
		t.Fatalf("first background failure should be failed without cooldown, got status=%s failCount=%d cooldown=%v", snap[0].Status, snap[0].FailCount, snap[0].CooldownUntil)
	}

	r.recordProbeNodeFailure("youtube.com", node, errors.New("probe failed twice"))
	snap = r.healthSnapshots("youtube.com")
	if snap[0].Status != "cooldown" || snap[0].CooldownUntil == nil || snap[0].FailCount != 2 {
		t.Fatalf("second background failure should enter cooldown, got status=%s failCount=%d cooldown=%v", snap[0].Status, snap[0].FailCount, snap[0].CooldownUntil)
	}
}

func TestForegroundFailureCooldownsImmediatelyAndSuccessClears(t *testing.T) {
	cfg := DefaultConfig()
	cfg.NodeCooldown = time.Hour
	r := NewSmartRouter(cfg)
	node := PoolNode{ID: "n1", Name: "node 1", Protocol: "trojan", Dialer: &DirectDialer{}}
	r.pool.Add(node)

	r.recordNodeFailure("openai.com", node, errors.New("selected node failed"))
	snap := r.healthSnapshots("openai.com")
	if snap[0].Status != "cooldown" || snap[0].CooldownUntil == nil || snap[0].FailCount != 1 {
		t.Fatalf("foreground failure should enter cooldown immediately, got status=%s failCount=%d cooldown=%v", snap[0].Status, snap[0].FailCount, snap[0].CooldownUntil)
	}

	r.recordNodeSuccess("openai.com", node, 123*time.Millisecond)
	snap = r.healthSnapshots("openai.com")
	if snap[0].Status != "ok" || snap[0].CooldownUntil != nil || snap[0].FailCount != 0 || snap[0].LastLatencyMs != 123 {
		t.Fatalf("success should clear cooldown, got status=%s failCount=%d cooldown=%v latency=%d", snap[0].Status, snap[0].FailCount, snap[0].CooldownUntil, snap[0].LastLatencyMs)
	}
}

type failingDialer struct{ err error }

func (d failingDialer) Dial(network, addr string) (net.Conn, error) { return nil, d.err }

func TestBackgroundProbeTraceMarksAllFailures(t *testing.T) {
	cfg := DefaultConfig()
	cfg.GlobalProbeConcurrency = 2
	r := NewSmartRouter(cfg)
	r.AddNode("n1", "node 1", "trojan", failingDialer{err: errors.New("node 1 failed")})
	r.AddNode("n2", "node 2", "vless", failingDialer{err: errors.New("node 2 failed")})

	domainKey := "youtube.com"
	batchID := "batch-fail"
	r.mu.Lock()
	r.probeRunning[domainKey] = true
	nodes := r.pool.All()
	r.probeTraces[domainKey] = &ProbeTrace{BatchID: batchID, Status: "running", NodeCount: 2, StartedAt: time.Now(), UpdatedAt: time.Now(), Nodes: initialProbeNodeResults(nodes)}
	r.probeSessions[domainKey] = map[string]bool{"session-fail": true}
	r.mu.Unlock()

	r.runBackgroundProbe("session-fail", batchID, "tcp", "www.youtube.com:443", domainKey, nodes)

	r.mu.RLock()
	probe := r.probeTraces[domainKey]
	running := r.probeRunning[domainKey]
	r.mu.RUnlock()
	if running {
		t.Fatalf("probe should no longer be running")
	}
	if probe == nil {
		t.Fatalf("probe trace missing")
	}
	if probe.Status != "failed" || probe.CompletedCount != 2 || probe.FailedCount != 2 || probe.BestNode != "" {
		t.Fatalf("unexpected failed probe trace: status=%s completed=%d failed=%d best=%q", probe.Status, probe.CompletedCount, probe.FailedCount, probe.BestNode)
	}
	if !strings.Contains(probe.LastError, "node") {
		t.Fatalf("last error should expose failure reason, got %q", probe.LastError)
	}
	if len(probe.Nodes) != 2 {
		t.Fatalf("expected two per-node probe results, got %d", len(probe.Nodes))
	}
	for _, node := range probe.Nodes {
		if node.Status != "failed" || node.Error == "" || node.FinishedAt == nil || node.StartedAt == nil {
			t.Fatalf("node detail should include failed status/error/timestamps, got %#v", node)
		}
	}
}

type controllableDialer struct {
	called  chan struct{}
	release chan struct{}
	err     error
	once    sync.Once
}

func (d *controllableDialer) Dial(network, addr string) (net.Conn, error) {
	d.once.Do(func() { close(d.called) })
	<-d.release
	return nil, d.err
}

type successfulDialer struct{}

func (d successfulDialer) Dial(network, addr string) (net.Conn, error) {
	client, server := net.Pipe()
	go func() {
		defer server.Close()
		_, _ = server.Read(make([]byte, 1))
	}()
	return client, nil
}

func TestBackgroundProbeAllFailedDoesNotStartCooldownWindow(t *testing.T) {
	cfg := DefaultConfig()
	cfg.DomainProbeCooldown = time.Hour
	r := NewSmartRouter(cfg)
	r.AddNode("n1", "node 1", "trojan", failingDialer{err: errors.New("node 1 failed")})

	domainKey := "retry-now.example"
	batchID := "batch-retry"
	nodes := r.pool.All()
	r.mu.Lock()
	r.probeRunning[domainKey] = true
	r.probeTraces[domainKey] = &ProbeTrace{BatchID: batchID, Status: "running", NodeCount: 1, StartedAt: time.Now(), UpdatedAt: time.Now(), Nodes: initialProbeNodeResults(nodes)}
	r.probeSessions[domainKey] = map[string]bool{"session-retry": true}
	r.mu.Unlock()

	r.runBackgroundProbe("session-retry", batchID, "tcp", "example.com:80", domainKey, nodes)

	r.mu.RLock()
	last := r.lastProbe[domainKey]
	probe := r.probeTraces[domainKey]
	r.mu.RUnlock()
	if !last.IsZero() {
		t.Fatalf("all-failed background probe must not save domain probe cooldown, got %s", last)
	}
	if probe.Status != "failed" || probe.FailedCount != 1 {
		t.Fatalf("expected failed probe trace with failure count, got status=%s failed=%d", probe.Status, probe.FailedCount)
	}

	retryDialer := &controllableDialer{called: make(chan struct{}), release: make(chan struct{}), err: errors.New("retry failed")}
	r.AddNode("n1", "node 1", "trojan", retryDialer)
	r.maybeStartBackgroundProbe("session-retry-next", "tcp", "example.com:80", domainKey)
	select {
	case <-retryDialer.called:
	case <-time.After(time.Second):
		t.Fatalf("next same-domain request should immediately start a new background probe after an all-failed batch")
	}

	r.mu.RLock()
	retryProbe := r.probeTraces[domainKey]
	r.mu.RUnlock()
	if retryProbe == nil || retryProbe.BatchID == batchID || retryProbe.Status != "running" {
		t.Fatalf("expected a fresh running probe trace, got %#v", retryProbe)
	}
	close(retryDialer.release)
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		r.mu.RLock()
		running := r.probeRunning[domainKey]
		r.mu.RUnlock()
		if !running {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("retry background probe did not finish after dialer release")
}

func TestBackgroundProbeSuccessStartsCooldownWindow(t *testing.T) {
	cfg := DefaultConfig()
	cfg.DomainProbeCooldown = time.Hour
	r := NewSmartRouter(cfg)
	r.AddNode("n1", "node 1", "trojan", successfulDialer{})

	domainKey := "success.example"
	batchID := "batch-ok"
	nodes := r.pool.All()
	r.mu.Lock()
	r.probeRunning[domainKey] = true
	r.probeTraces[domainKey] = &ProbeTrace{BatchID: batchID, Status: "running", NodeCount: 1, StartedAt: time.Now(), UpdatedAt: time.Now(), Nodes: initialProbeNodeResults(nodes)}
	r.probeSessions[domainKey] = map[string]bool{"session-ok": true}
	r.mu.Unlock()

	r.runBackgroundProbe("session-ok", batchID, "tcp", "example.com:80", domainKey, nodes)

	r.mu.RLock()
	last := r.lastProbe[domainKey]
	probe := r.probeTraces[domainKey]
	r.mu.RUnlock()
	if last.IsZero() {
		t.Fatalf("successful background probe should save domain probe cooldown")
	}
	if probe.Status != "completed" || probe.BestNode != "n1" || probe.CompletedCount != 1 {
		t.Fatalf("expected completed probe trace with best node, got status=%s best=%q completed=%d", probe.Status, probe.BestNode, probe.CompletedCount)
	}
}

func TestReportSessionNoDataEvictsDomainBestAndCoolsSelectedNode(t *testing.T) {
	cfg := DefaultConfig()
	cfg.NodeCooldown = time.Hour
	r := NewSmartRouter(cfg)
	node := PoolNode{ID: "n1", Name: "node 1", Protocol: "trojan", Dialer: &DirectDialer{}}
	r.pool.Add(node)
	r.cache.Set("x.com", node.ID, node.Name, 10*time.Millisecond, 0)
	now := time.Now()
	r.mu.Lock()
	r.traces["session-empty"] = &DecisionTrace{
		SessionID:      "session-empty",
		DomainKey:      "x.com",
		FinalPath:      "proxy",
		SelectedNode:   node.ID,
		SelectedName:   node.Name,
		ProxyResult:    &PathResult{Path: "proxy", NodeID: node.ID, NodeName: node.Name, Protocol: node.Protocol, Status: "success"},
		DecisionSteps:  []DecisionStep{{At: now, Stage: "finish", Path: "proxy", Status: "selected", NodeID: node.ID, NodeName: node.Name}},
		DomainPolicy:   []NodeHealthSnapshot{},
		StartedAt:      now,
		UpdatedAt:      now,
		DecisionMode:   cfg.Mode,
		SelectedReason: "proxy dial succeeded",
	}
	r.mu.Unlock()

	r.ReportSessionResult("session-empty", 0, 1800, 0, 2*time.Second)

	if entry := r.cache.Get("x.com"); entry != nil {
		t.Fatalf("no-data selected node should evict cached domain best, got %#v", entry)
	}
	snap := r.healthSnapshots("x.com")
	if len(snap) != 1 || snap[0].Status != "cooldown" || snap[0].CooldownUntil == nil || snap[0].FailCount != 1 {
		t.Fatalf("no-data selected node should enter cooldown, got %#v", snap)
	}
	tr, ok := r.GetTrace("session-empty")
	if !ok || tr.DataStatus != "no_data" || tr.ProxyResult == nil || tr.ProxyResult.Status != "failed" || tr.FinalPath != "failed" {
		t.Fatalf("trace should expose no-data failure, got ok=%v trace=%#v", ok, tr)
	}
	last := tr.DecisionSteps[len(tr.DecisionSteps)-1]
	if last.Stage != "session_result" || last.Status != "no_data" {
		t.Fatalf("expected session_result no_data step, got %#v", last)
	}
}

func TestReportSessionNoDataCoolsDirectSoNextRequestUsesProxy(t *testing.T) {
	cfg := DefaultConfig()
	cfg.NodeCooldown = time.Hour
	r := NewSmartRouter(cfg)
	proxyDialer := successfulDialer{}
	r.AddNode("direct", "直连", "direct", &DirectDialer{})
	r.AddNode("n1", "node 1", "trojan", proxyDialer)
	now := time.Now()
	r.mu.Lock()
	r.traces["direct-empty"] = &DecisionTrace{
		SessionID:    "direct-empty",
		DomainKey:    "x.com",
		FinalPath:    "direct",
		SelectedNode: "direct",
		SelectedName: "直连",
		DirectResult: &PathResult{Path: "direct", Status: "success"},
		StartedAt:    now,
		UpdatedAt:    now,
		DecisionMode: cfg.Mode,
	}
	r.mu.Unlock()
	r.ReportSessionResult("direct-empty", 0, 1000, 0, time.Second)

	conn, err := r.DialWithSession("after-direct-empty", "tcp", "x.com:80")
	if err != nil {
		t.Fatalf("expected proxy to be used while direct is cooled, got %v", err)
	}
	_ = conn.Close()
	tr, ok := r.GetTrace("after-direct-empty")
	if !ok {
		t.Fatalf("missing trace")
	}
	if tr.FinalPath != "proxy" || tr.SelectedNode != "n1" {
		t.Fatalf("direct cooldown should force proxy path, got final=%s selected=%s", tr.FinalPath, tr.SelectedNode)
	}
	foundSkip := false
	for _, step := range tr.DecisionSteps {
		if step.Stage == "direct" && step.Status == "cooldown" {
			foundSkip = true
		}
	}
	if !foundSkip {
		t.Fatalf("trace should explain direct cooldown skip: %#v", tr.DecisionSteps)
	}
}

func TestProxyCandidateUsesFullDomainKeyAndLargeDownloadSpeed(t *testing.T) {
	cfg := DefaultConfig()
	cfg.LoadBalanceEnabled = true
	cfg.SpeedProbeMinBytes = 50 * 1024
	r := NewSmartRouter(cfg)
	slowFastByteNode := PoolNode{ID: "latency", Name: "low latency", Protocol: "trojan", Dialer: &DirectDialer{}}
	fastDownloadNode := PoolNode{ID: "speed", Name: "high speed", Protocol: "vless", Dialer: &DirectDialer{}}
	r.pool.Add(slowFastByteNode)
	r.pool.Add(fastDownloadNode)

	// Different subdomains must not share the same domain policy anymore.
	r.recordNodeSuccessMetrics("www.youtube.com", slowFastByteNode, 20*time.Millisecond, 2, 128*1024)
	r.recordNodeSuccessMetrics("www.youtube.com", fastDownloadNode, 80*time.Millisecond, 20, 128*1024)
	r.recordNodeSuccessMetrics("m.youtube.com", slowFastByteNode, 10*time.Millisecond, 0, 0)

	n, src := r.selectProxyCandidate("", "www.youtube.com")
	if n == nil || n.ID != "speed" || !strings.Contains(src, "domain_speed_best") {
		t.Fatalf("large-response domain should prefer download speed, got node=%v src=%s", n, src)
	}

	n, src = r.selectProxyCandidate("", "m.youtube.com")
	if n == nil || n.ID != "latency" || !strings.Contains(src, "domain_latency_best") {
		t.Fatalf("full subdomain policy should stay isolated and use its own latency data, got node=%v src=%s", n, src)
	}
}

func TestBetterProbeCandidatePrefersSpeedOnlyAfterEnoughBytes(t *testing.T) {
	minBytes := int64(50 * 1024)
	lowLatency := probeMeasurement{Latency: 20 * time.Millisecond, SpeedMbps: 1, DownloadBytes: 16 * 1024}
	highSpeedTooSmall := probeMeasurement{Latency: 80 * time.Millisecond, SpeedMbps: 100, DownloadBytes: 16 * 1024}
	if betterProbeCandidate(highSpeedTooSmall, lowLatency, false, minBytes) {
		t.Fatalf("small probe bodies should not override lower latency just because speed is higher")
	}

	highSpeedLarge := probeMeasurement{Latency: 80 * time.Millisecond, SpeedMbps: 100, DownloadBytes: 128 * 1024}
	if !betterProbeCandidate(highSpeedLarge, lowLatency, false, minBytes) {
		t.Fatalf("large probe bodies should prefer measured download speed over latency")
	}
}

func TestSortProbeNodesDefaultsSuccessesByLatency(t *testing.T) {
	nodes := []ProbeNodeResult{
		{NodeID: "slow", NodeName: "slow", Status: "success", Latency: 90 * time.Millisecond, SpeedMbps: 50},
		{NodeID: "failed", NodeName: "failed", Status: "failed", Latency: 1 * time.Millisecond},
		{NodeID: "fast", NodeName: "fast", Status: "success", Latency: 20 * time.Millisecond, SpeedMbps: 1},
	}
	sortProbeNodes(nodes)
	if got := []string{nodes[0].NodeID, nodes[1].NodeID, nodes[2].NodeID}; got[0] != "fast" || got[1] != "slow" || got[2] != "failed" {
		t.Fatalf("probe node display should sort successful nodes by latency before failures, got %v", got)
	}
}

func TestDirectTimeoutSelectedProxyCoolsDirectForNextRequest(t *testing.T) {
	cfg := DefaultConfig()
	cfg.DirectFirstWindow = 5 * time.Millisecond
	cfg.DirectFirstMaxWindow = 5 * time.Millisecond
	cfg.NodeCooldown = time.Hour
	cfg.BackgroundProbeEnabled = false
	r := NewSmartRouter(cfg)
	r.AddNode("n1", "node 1", "trojan", successfulDialer{})

	conn, err := r.DialWithSession("direct-timeout-first", "tcp", "203.0.113.1:81")
	if err != nil {
		t.Fatalf("expected proxy to win when direct misses the UX window, got %v", err)
	}
	_ = conn.Close()
	if _, cooling := r.directCooling("203.0.113.1"); !cooling {
		t.Fatalf("direct timeout before proxy selection should put the full domain/IP key into direct cooldown")
	}

	conn, err = r.DialWithSession("direct-timeout-second", "tcp", "203.0.113.1:81")
	if err != nil {
		t.Fatalf("expected proxy while direct is cooled, got %v", err)
	}
	_ = conn.Close()
	tr, ok := r.GetTrace("direct-timeout-second")
	if !ok || tr.FinalPath != "proxy" || tr.SelectedNode != "n1" {
		t.Fatalf("second request should skip direct and use proxy, ok=%v trace=%#v", ok, tr)
	}
	foundCooldown := false
	for _, step := range tr.DecisionSteps {
		if step.Stage == "direct" && step.Status == "cooldown" {
			foundCooldown = true
		}
	}
	if !foundCooldown {
		t.Fatalf("second trace should explain direct cooldown, got %#v", tr.DecisionSteps)
	}
}

func TestCachedBackgroundBestIsUsedForSameFullDomain(t *testing.T) {
	cfg := DefaultConfig()
	cfg.LoadBalanceEnabled = true
	r := NewSmartRouter(cfg)
	node := PoolNode{ID: "best", Name: "background best", Protocol: "vless", Dialer: &DirectDialer{}}
	other := PoolNode{ID: "other", Name: "other", Protocol: "trojan", Dialer: &DirectDialer{}}
	r.pool.Add(other)
	r.pool.Add(node)
	r.recordNodeSuccessMetrics("api.x.com", node, 35*time.Millisecond, 8, 128*1024)
	r.cache.Set("api.x.com", node.ID, node.Name, 35*time.Millisecond, 8)

	selected, src := r.selectProxyCandidate("same-domain", "api.x.com")
	if selected == nil || selected.ID != "best" || src != "domain_best" {
		t.Fatalf("same full domain should reuse cached background best when it is the only known usable node, got node=%v src=%s", selected, src)
	}

	if entry := r.cache.Get("x.com"); entry != nil {
		t.Fatalf("full-domain cache must not leak api.x.com result into x.com, got %#v", entry)
	}
}

func TestLoadBalancesAcrossSeveralFastDomainNodes(t *testing.T) {
	cfg := DefaultConfig()
	cfg.LoadBalanceEnabled = true
	cfg.SpeedProbeMinBytes = 50 * 1024
	r := NewSmartRouter(cfg)
	fastA := PoolNode{ID: "fast-a", Name: "fast A", Protocol: "vless", Dialer: &DirectDialer{}}
	fastB := PoolNode{ID: "fast-b", Name: "fast B", Protocol: "trojan", Dialer: &DirectDialer{}}
	slow := PoolNode{ID: "slow", Name: "slow", Protocol: "vmess", Dialer: &DirectDialer{}}
	r.pool.Add(fastA)
	r.pool.Add(fastB)
	r.pool.Add(slow)
	r.recordNodeSuccessMetrics("video.example.com", fastA, 80*time.Millisecond, 20, 128*1024)
	r.recordNodeSuccessMetrics("video.example.com", fastB, 90*time.Millisecond, 18, 128*1024)
	r.recordNodeSuccessMetrics("video.example.com", slow, 20*time.Millisecond, 5, 128*1024)

	got := make([]string, 0, 4)
	for i := 0; i < 4; i++ {
		n, src := r.selectProxyCandidate("video-balance", "video.example.com")
		if n == nil {
			t.Fatalf("expected a candidate")
		}
		if !strings.Contains(src, "domain_speed_best+load_balanced(2)") {
			t.Fatalf("expected speed-based load-balanced source, got %s", src)
		}
		got = append(got, n.ID)
	}
	want := []string{"fast-a", "fast-b", "fast-a", "fast-b"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("expected round-robin among the two fast nodes, got %v want %v", got, want)
		}
	}
}

func TestGlobalFallbackIgnoresTCPOnlySuccessWithoutResponseData(t *testing.T) {
	cfg := DefaultConfig()
	cfg.LoadBalanceEnabled = true
	r := NewSmartRouter(cfg)
	tcpOnly := PoolNode{ID: "tcp-only", Name: "tcp only", Protocol: "trojan", Dialer: &DirectDialer{}}
	dataNode := PoolNode{ID: "data", Name: "data node", Protocol: "vless", Dialer: &DirectDialer{}}
	r.pool.Add(tcpOnly)
	r.pool.Add(dataNode)
	r.recordNodeSuccessMetrics("api.example.com", tcpOnly, 10*time.Millisecond, 0, 0)
	r.recordNodeSuccessMetrics("www.google.com", dataNode, 80*time.Millisecond, 3, 4096)

	selected, src := r.selectProxyCandidate("new-domain", "new.example.com")
	if selected == nil || selected.ID != "data" || !strings.Contains(src, "global_fastest") {
		t.Fatalf("global fallback should ignore tcp-only no-data successes, got node=%v src=%s", selected, src)
	}
}

func TestReportSessionSuccessUsesCompletedDurationForRouteHealth(t *testing.T) {
	cfg := DefaultConfig()
	r := NewSmartRouter(cfg)
	node := PoolNode{ID: "n1", Name: "node 1", Protocol: "trojan", Dialer: &DirectDialer{}}
	r.pool.Add(node)
	now := time.Now()
	r.mu.Lock()
	r.traces["session-data"] = &DecisionTrace{
		SessionID:     "session-data",
		DomainKey:     "video.example.com",
		FinalPath:     "proxy",
		SelectedNode:  node.ID,
		SelectedName:  node.Name,
		ProxyResult:   &PathResult{Path: "proxy", NodeID: node.ID, NodeName: node.Name, Protocol: node.Protocol, Status: "success", Latency: 100 * time.Microsecond},
		DecisionSteps: []DecisionStep{{At: now, Stage: "finish", Path: "proxy", Status: "selected", NodeID: node.ID, NodeName: node.Name}},
		StartedAt:     now,
		UpdatedAt:     now,
		DecisionMode:  cfg.Mode,
	}
	r.mu.Unlock()

	r.ReportSessionResult("session-data", 128*1024, 2048, 0, 2*time.Second)

	snap := r.healthSnapshots("video.example.com")
	if len(snap) != 1 || snap[0].Status != "ok" || snap[0].LastLatencyMs != 2000 {
		t.Fatalf("successful route health should use completed session duration, got %#v", snap)
	}
	entry := r.cache.Get("video.example.com")
	if entry == nil || entry.BestNode != node.ID || entry.Latency != 2*time.Second {
		t.Fatalf("domain cache should store completed session duration, got %#v", entry)
	}
}

func TestGlobalFallbackPrefersDownloadSpeedForLargeObservedResponses(t *testing.T) {
	cfg := DefaultConfig()
	cfg.LoadBalanceEnabled = true
	cfg.SpeedProbeMinBytes = 50 * 1024
	r := NewSmartRouter(cfg)
	lowLatencySlow := PoolNode{ID: "low-latency", Name: "low latency slow", Protocol: "trojan", Dialer: &DirectDialer{}}
	highLatencyFast := PoolNode{ID: "fast", Name: "high latency fast", Protocol: "vless", Dialer: &DirectDialer{}}
	r.pool.Add(lowLatencySlow)
	r.pool.Add(highLatencyFast)
	r.recordNodeSuccessMetrics("www.google.com", lowLatencySlow, 50*time.Millisecond, 1, 128*1024)
	r.recordNodeSuccessMetrics("www.youtube.com", highLatencyFast, 2*time.Second, 20, 128*1024)

	selected, src := r.selectProxyCandidate("new-video-domain", "video.example.com")
	if selected == nil || selected.ID != "fast" || !strings.Contains(src, "global_speed_best") {
		t.Fatalf("large-response global fallback should prefer observed download speed, got node=%v src=%s", selected, src)
	}
}
