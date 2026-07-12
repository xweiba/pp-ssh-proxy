package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"ssh-proxy/internal/models"
)

func TestParseProtocolAllowlistNormalizesHy2(t *testing.T) {
	allow := parseProtocolAllowlist(" vless, HY2 ,trojan ")
	if !allow["vless"] || !allow["hysteria2"] || !allow["trojan"] {
		t.Fatalf("allowlist not normalized: %#v", allow)
	}
	if allow["hy2"] {
		t.Fatalf("hy2 should be normalized to hysteria2: %#v", allow)
	}
}

func TestSelectServersFiltersProtocolsAndLimitsPerProtocol(t *testing.T) {
	servers := []*models.Server{
		{Name: "v1", Protocol: "vless"},
		{Name: "v2", Protocol: "vless"},
		{Name: "h1", Protocol: "hy2"},
		{Name: "t1", Protocol: "trojan"},
		{Name: "x", Protocol: "ssh"},
	}
	selected := selectServers(servers, 1, parseProtocolAllowlist("vless,hysteria2"))
	if len(selected) != 2 {
		t.Fatalf("expected two selected nodes, got %d: %#v", len(selected), selected)
	}
	if selected[0].Name != "v1" || selected[1].Name != "h1" {
		t.Fatalf("unexpected selection order/content: %#v", selected)
	}
	if selected[1].Protocol != "hysteria2" {
		t.Fatalf("hy2 protocol should be normalized in selected node, got %q", selected[1].Protocol)
	}
}

func TestRequestTargetRequiresSuccessfulStatusAndBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			_, _ = w.Write([]byte("hello"))
		case "/not-found":
			http.Error(w, "missing", http.StatusNotFound)
		case "/empty":
			w.WriteHeader(http.StatusOK)
		case "/server-error":
			http.Error(w, "bad", http.StatusBadGateway)
		}
	}))
	defer server.Close()

	ok := requestTarget(mustClient(t), target{name: "ok", url: server.URL + "/ok"}, time.Second)
	if !ok.Success || ok.HTTPStatus != http.StatusOK || ok.DownloadBytes == 0 || ok.Duration <= 0 || ok.DownloadMbps <= 0 {
		t.Fatalf("expected 200 with body to be successful, got %#v", ok)
	}

	for _, tc := range []struct {
		name string
		path string
		code int
	}{
		{name: "http 404 is not success even with body", path: "/not-found", code: http.StatusNotFound},
		{name: "http 200 without data is not success", path: "/empty", code: http.StatusOK},
		{name: "http 5xx is not success", path: "/server-error", code: http.StatusBadGateway},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := requestTarget(mustClient(t), target{name: tc.name, url: server.URL + tc.path}, time.Second)
			if res.Success {
				t.Fatalf("expected failure, got %#v", res)
			}
			if res.HTTPStatus != tc.code {
				t.Fatalf("expected status %d, got %#v", tc.code, res)
			}
			if res.Error == "" {
				t.Fatalf("expected actionable error, got %#v", res)
			}
		})
	}
}

func mustClient(t *testing.T) *http.Client {
	t.Helper()
	return &http.Client{Timeout: time.Second}
}

func TestRequestTargetCapturesTransportErrorDuration(t *testing.T) {
	res := requestTarget(mustClient(t), target{name: "bad", url: "http://127.0.0.1:1/"}, 50*time.Millisecond)
	if res.Success || res.Error == "" || res.Duration <= 0 {
		t.Fatalf("expected transport failure with duration, got %#v", res)
	}
	if res.HTTPStatus != 0 {
		t.Fatalf("transport failure should not fake HTTP status: %#v", res)
	}
	if got := fmt.Sprint(res.UploadBytes); got == "" {
		t.Fatalf("upload bytes should be printable")
	}
}
