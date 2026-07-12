package manager

import (
	"testing"

	"ssh-proxy/internal/models"
)

func TestRoutePriorityPrefersUsableHTTPSCandidates(t *testing.T) {
	trojan := models.Server{Name: "C Series - HK 29", Protocol: "trojan", Host: "hk.example.com"}
	vless := models.Server{Name: "A Series - HK 07", Protocol: "vless", Host: "hk-vless.example.com"}
	ipv6Trojan := models.Server{Name: "AC Series - HK 01 (IPv6)", Protocol: "trojan", Host: "hk-ipv6.example.com"}

	if !(routePriority(trojan) < routePriority(vless)) {
		t.Fatalf("expected trojan priority before vless: trojan=%d vless=%d", routePriority(trojan), routePriority(vless))
	}
	if !(routePriority(trojan) < routePriority(ipv6Trojan)) {
		t.Fatalf("expected non-IPv6 trojan priority before IPv6 trojan: trojan=%d ipv6=%d", routePriority(trojan), routePriority(ipv6Trojan))
	}
}
