package router

import (
	"net"
	"net/url"
	"strings"
)

// NormalizeDomain converts request hosts to a stable full-host domain key.
// Examples: www.youtube.com -> www.youtube.com, rr.googlevideo.com ->
// rr.googlevideo.com. IPs and localhost-style names are returned as-is.
func NormalizeDomain(host string) string {
	host = strings.TrimSpace(strings.ToLower(host))
	if u, err := url.Parse(host); err == nil && u.Host != "" {
		host = u.Host
	}
	host = strings.TrimSuffix(host, ".")
	if host == "" {
		return host
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = strings.TrimSuffix(strings.ToLower(h), ".")
	}
	host = strings.Trim(host, "[]")
	if ip := net.ParseIP(host); ip != nil {
		return host
	}
	return host
}
