package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"ssh-proxy/internal/config"
	"ssh-proxy/internal/logger"
	"ssh-proxy/internal/models"
	"ssh-proxy/internal/protocolengine"
	"ssh-proxy/internal/subscription"
)

type target struct {
	name string
	url  string
}

type targetResult struct {
	Name          string
	URL           string
	Success       bool
	HTTPStatus    int
	Duration      time.Duration
	DownloadBytes int64
	UploadBytes   int64
	DownloadMbps  float64
	UploadMbps    float64
	Error         string
}

type nodeResult struct {
	server     models.Server
	targetsOK  int
	targetsRun int
	available  bool
	errors     []string
}

func main() {
	urlFlag := flag.String("url", os.Getenv("PP_PROXY_LIVE_SUB_URL"), "subscription URL to fetch (or PP_PROXY_LIVE_SUB_URL)")
	perProtocol := flag.Int("per-protocol", 0, "max nodes to test per protocol after filtering; 0 means all")
	protocolList := flag.String("protocols", "", "optional comma-separated protocol allowlist, e.g. vless,trojan; empty tests all supported protocols")
	timeout := flag.Duration("timeout", 25*time.Second, "timeout per HTTP target request")
	concurrency := flag.Int("concurrency", 4, "number of nodes to test concurrently")
	flag.Parse()

	if strings.TrimSpace(*urlFlag) == "" {
		fmt.Fprintln(os.Stderr, "missing -url or PP_PROXY_LIVE_SUB_URL")
		os.Exit(2)
	}
	if *concurrency <= 0 {
		*concurrency = 1
	}

	if err := logger.Init(); err != nil {
		fmt.Fprintf(os.Stderr, "init logger: %v\n", err)
		os.Exit(1)
	}
	smokeLog, closeLog, err := newSmokeLogger()
	if err != nil {
		fmt.Fprintf(os.Stderr, "open smoke log: %v\n", err)
		os.Exit(1)
	}
	defer closeLog()

	smokeLog.Printf("[smoke] start url=%s per_protocol=%d protocols=%q timeout=%s concurrency=%d", logger.Redact(*urlFlag), *perProtocol, *protocolList, timeout.String(), *concurrency)
	servers, err := subscription.FetchURL(*urlFlag)
	if err != nil {
		smokeLog.Printf("[smoke] fetch_failed error=%v", err)
		fmt.Fprintf(os.Stderr, "fetch subscription failed: %v\n", err)
		os.Exit(1)
	}
	filter := subscription.FilterServersByName(servers, config.DefaultExcludeNameKeywords())
	smokeLog.Printf("[smoke] parsed=%d kept=%d filtered=%d", len(servers), len(filter.Kept), len(filter.Filtered))

	selected := selectServers(filter.Kept, *perProtocol, parseProtocolAllowlist(*protocolList))
	if len(selected) == 0 {
		smokeLog.Printf("[smoke] no supported nodes after filtering")
		fmt.Fprintln(os.Stderr, "no supported nodes after filtering")
		os.Exit(1)
	}
	smokeLog.Printf("[smoke] selected=%d protocol_distribution=%s", len(selected), protocolDistribution(selected))

	targets := []target{
		{name: "google-search", url: "https://www.google.com/search?q=pp-ssh-proxy-smoke"},
		{name: "x", url: "https://x.com/"},
		{name: "youtube-video", url: "https://www.youtube.com/watch?v=dQw4w9WgXcQ"},
	}

	jobs := make(chan models.Server)
	results := make(chan nodeResult)
	var index int64
	var wg sync.WaitGroup
	for i := 0; i < *concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for server := range jobs {
				idx := atomic.AddInt64(&index, 1)
				if server.ID == "" {
					server.ID = fmt.Sprintf("smoke-%s-%d", server.Protocol, idx)
				}
				results <- testNode(smokeLog, server, targets, *timeout)
			}
		}()
	}
	go func() {
		for _, server := range selected {
			jobs <- *server
		}
		close(jobs)
		wg.Wait()
		close(results)
	}()

	summary := map[string]struct{ tested, available, targetsOK, targetsRun int }{}
	failed := 0
	for result := range results {
		entry := summary[result.server.Protocol]
		entry.tested++
		entry.targetsOK += result.targetsOK
		entry.targetsRun += result.targetsRun
		if result.available {
			entry.available++
		} else {
			failed++
		}
		summary[result.server.Protocol] = entry
	}

	protocols := make([]string, 0, len(summary))
	for protocol := range summary {
		protocols = append(protocols, protocol)
	}
	sort.Strings(protocols)
	fmt.Printf("Smoke log: %s\n", logger.Path("proxy-smoke.log"))
	for _, protocol := range protocols {
		entry := summary[protocol]
		fmt.Printf("%s: available %d / tested %d, targets_ok %d / %d\n", protocol, entry.available, entry.tested, entry.targetsOK, entry.targetsRun)
	}
	smokeLog.Printf("[smoke] complete protocols=%d failed_nodes=%d", len(protocols), failed)
	if failed == len(selected) {
		os.Exit(1)
	}
}

func newSmokeLogger() (*log.Logger, func(), error) {
	path := logger.Path("proxy-smoke.log")
	if err := os.MkdirAll(strings.TrimSuffix(path, "/proxy-smoke.log"), 0o700); err != nil {
		return nil, func() {}, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, func() {}, err
	}
	return log.New(io.MultiWriter(f, os.Stderr), "[SMOKE] ", log.LstdFlags|log.Lmicroseconds|log.Lshortfile), func() { _ = f.Close() }, nil
}

func selectServers(servers []*models.Server, perProtocol int, allowlist map[string]bool) []*models.Server {
	supported := map[string]bool{
		"ss": true, "trojan": true, "vmess": true, "vless": true, "hysteria2": true, "hy2": true, "anytls": true,
	}
	counts := map[string]int{}
	selected := make([]*models.Server, 0, len(servers))
	for _, server := range servers {
		if server == nil {
			continue
		}
		protocol := strings.ToLower(strings.TrimSpace(server.Protocol))
		if !supported[protocol] {
			continue
		}
		if protocol == "hy2" {
			protocol = "hysteria2"
			server.Protocol = protocol
		}
		if len(allowlist) > 0 && !allowlist[protocol] {
			continue
		}
		if perProtocol > 0 && counts[protocol] >= perProtocol {
			continue
		}
		counts[protocol]++
		selected = append(selected, server)
	}
	return selected
}

func parseProtocolAllowlist(raw string) map[string]bool {
	allow := map[string]bool{}
	for _, part := range strings.Split(raw, ",") {
		protocol := strings.ToLower(strings.TrimSpace(part))
		if protocol == "" {
			continue
		}
		if protocol == "hy2" {
			protocol = "hysteria2"
		}
		allow[protocol] = true
	}
	return allow
}

func protocolDistribution(servers []*models.Server) string {
	counts := map[string]int{}
	for _, server := range servers {
		if server != nil {
			counts[server.Protocol]++
		}
	}
	protocols := make([]string, 0, len(counts))
	for protocol := range counts {
		protocols = append(protocols, protocol)
	}
	sort.Strings(protocols)
	parts := make([]string, 0, len(protocols))
	for _, protocol := range protocols {
		parts = append(parts, fmt.Sprintf("%s=%d", protocol, counts[protocol]))
	}
	return strings.Join(parts, ",")
}

func testNode(smokeLog *log.Logger, server models.Server, targets []target, timeout time.Duration) nodeResult {
	result := nodeResult{server: server, targetsRun: len(targets)}
	smokeLog.Printf("[node] start node=%s name=%q protocol=%s endpoint=%s:%d", server.ID, logger.SafeNodeName(server.Name), server.Protocol, server.Host, server.Port)
	dialer, err := protocolengine.NewEmbeddedSingBoxDialer(server)
	if err != nil {
		result.errors = append(result.errors, err.Error())
		smokeLog.Printf("[node] unsupported node=%s protocol=%s error=%v", server.ID, server.Protocol, err)
		return result
	}
	defer func() { _ = dialer.Close() }()

	client := &http.Client{
		Timeout: timeout + 5*time.Second,
		Transport: &http.Transport{
			Proxy: nil,
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				return dialer.DialContext(ctx, network, addr)
			},
			ForceAttemptHTTP2: true,
		},
	}
	for _, tgt := range targets {
		res := requestTarget(client, tgt, timeout)
		if res.Success {
			result.targetsOK++
			smokeLog.Printf("[target] ok node=%s protocol=%s target=%s status=%d duration=%s download_bytes=%d download_mbps=%.3f upload_bytes=%d upload_mbps=%.3f", server.ID, server.Protocol, tgt.name, res.HTTPStatus, res.Duration, res.DownloadBytes, res.DownloadMbps, res.UploadBytes, res.UploadMbps)
			continue
		}
		errText := res.Error
		if errText == "" {
			errText = "unknown error"
		}
		result.errors = append(result.errors, tgt.name+": "+errText)
		smokeLog.Printf("[target] failed node=%s protocol=%s target=%s status=%d duration=%s download_bytes=%d download_mbps=%.3f upload_bytes=%d upload_mbps=%.3f error=%s", server.ID, server.Protocol, tgt.name, res.HTTPStatus, res.Duration, res.DownloadBytes, res.DownloadMbps, res.UploadBytes, res.UploadMbps, errText)
	}
	result.available = result.targetsOK == len(targets)
	smokeLog.Printf("[node] complete node=%s protocol=%s targets_ok=%d/%d available=%t", server.ID, server.Protocol, result.targetsOK, result.targetsRun, result.available)
	return result
}

func requestTarget(client *http.Client, tgt target, timeout time.Duration) (res targetResult) {
	res = targetResult{Name: tgt.name, URL: tgt.url}
	started := time.Now()
	defer func() {
		res.Duration = time.Since(started)
		seconds := res.Duration.Seconds()
		if seconds > 0 {
			res.DownloadMbps = float64(res.DownloadBytes) * 8 / seconds / 1_000_000
			res.UploadMbps = float64(res.UploadBytes) * 8 / seconds / 1_000_000
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, tgt.url, nil)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 pp-ssh-proxy-smoke/1.0")
	if tgt.name == "youtube-video" {
		req.Header.Set("Range", "bytes=0-2047")
	}
	res.UploadBytes = estimateHTTPRequestBytes(req)

	resp, err := client.Do(req)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	defer resp.Body.Close()
	res.HTTPStatus = resp.StatusCode

	n, readErr := io.Copy(io.Discard, io.LimitReader(resp.Body, 512*1024))
	res.DownloadBytes = n
	if readErr != nil {
		res.Error = readErr.Error()
		return res
	}
	if resp.StatusCode >= http.StatusBadRequest {
		res.Error = fmt.Sprintf("HTTP %d", resp.StatusCode)
		return res
	}
	if n <= 0 {
		res.Error = "no response body data"
		return res
	}
	res.Success = true
	return res
}

func estimateHTTPRequestBytes(req *http.Request) int64 {
	if req == nil || req.URL == nil {
		return 0
	}
	// Smoke requests are GETs. Count the request line and headers as upload bytes
	// so the log shows a real outbound payload even without an HTTP body.
	var n int64
	requestURI := req.URL.RequestURI()
	if requestURI == "" {
		requestURI = "/"
	}
	n += int64(len(req.Method) + 1 + len(requestURI) + len(" HTTP/1.1\r\n"))
	if req.Host != "" {
		n += int64(len("Host: ") + len(req.Host) + len("\r\n"))
	} else {
		n += int64(len("Host: ") + len(req.URL.Host) + len("\r\n"))
	}
	for key, values := range req.Header {
		for _, value := range values {
			n += int64(len(key) + len(": ") + len(value) + len("\r\n"))
		}
	}
	n += int64(len("\r\n"))
	return n
}
