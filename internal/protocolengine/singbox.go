package protocolengine

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-box/adapter/inbound"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/adapter/service"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/dns/transport/local"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/protocol/anytls"
	"github.com/sagernet/sing-box/protocol/http"
	"github.com/sagernet/sing-box/protocol/hysteria2"
	"github.com/sagernet/sing-box/protocol/shadowsocks"
	"github.com/sagernet/sing-box/protocol/socks"
	"github.com/sagernet/sing-box/protocol/trojan"
	"github.com/sagernet/sing-box/protocol/vless"
	"github.com/sagernet/sing-box/protocol/vmess"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"ssh-proxy/internal/buildfeatures"
	"ssh-proxy/internal/logger"
	"ssh-proxy/internal/models"
)

// EmbeddedSingBoxDialer executes exactly one selected non-SSH node through
// sing-box's in-process outbound implementation. It does not start an external
// sing-box process and it does not receive the full node pool.
type EmbeddedSingBoxDialer struct {
	server models.Server

	mu       sync.Mutex
	started  bool
	box      *box.Box
	outbound N.Dialer
}

// NewEmbeddedSingBoxDialer returns a per-node embedded sing-box dialer.
func NewEmbeddedSingBoxDialer(server models.Server) (*EmbeddedSingBoxDialer, error) {
	proto := normalizeProtocol(server.Protocol)
	switch proto {
	case "ss", "trojan", "vmess", "vless", "hysteria2", "anytls", "socks5", "http":
	default:
		return nil, fmt.Errorf("embedded sing-box does not support protocol %q", server.Protocol)
	}
	if strings.TrimSpace(server.Host) == "" || server.Port <= 0 {
		return nil, fmt.Errorf("invalid node endpoint for protocol %s", server.Protocol)
	}
	return &EmbeddedSingBoxDialer{server: server}, nil
}

func (d *EmbeddedSingBoxDialer) Dial(network, addr string) (net.Conn, error) {
	return d.DialContext(context.Background(), network, addr)
}

// DialContext dials through the selected embedded outbound.
func (d *EmbeddedSingBoxDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	start := time.Now()
	outboundDialer, err := d.ensureStarted()
	if err != nil {
		logger.Proxy().Printf("[protocol] engine=embedded-singbox node=%s protocol=%s start_error=%v", d.safeNode(), d.server.Protocol, err)
		return nil, err
	}

	destination := M.ParseSocksaddr(addr)
	if !destination.IsValid() {
		return nil, fmt.Errorf("invalid destination address: %s", addr)
	}

	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Some sing-box transports (notably V2Ray gRPC used by Trojan/VLESS) bind
	// the supplied context to the lifetime of the returned stream, not just the
	// handshake. Do not pass a context that the caller/router will cancel right
	// after DialContext returns, otherwise the stream is closed immediately and
	// HTTPS requests fail later with write EOF. Timeout enforcement lives in the
	// caller-side wrapper; the live connection must own its own background context.
	streamCtx := context.WithoutCancel(ctx)

	logger.Proxy().Printf("[protocol] engine=embedded-singbox node=%s protocol=%s dial network=%s destination=%s", d.safeNode(), d.server.Protocol, network, addr)
	conn, err := outboundDialer.DialContext(streamCtx, network, destination)
	if err != nil {
		logger.Proxy().Printf("[protocol] engine=embedded-singbox node=%s protocol=%s dial_failed destination=%s duration=%s error=%v", d.safeNode(), d.server.Protocol, addr, time.Since(start), err)
		return nil, err
	}
	logger.Proxy().Printf("[protocol] engine=embedded-singbox node=%s protocol=%s dial_ok destination=%s duration=%s", d.safeNode(), d.server.Protocol, addr, time.Since(start))
	return conn, nil
}

func (d *EmbeddedSingBoxDialer) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.started = false
	d.outbound = nil
	if d.box != nil {
		b := d.box
		d.box = nil
		return b.Close()
	}
	return nil
}

func (d *EmbeddedSingBoxDialer) ensureStarted() (N.Dialer, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.started && d.outbound != nil {
		return d.outbound, nil
	}

	outboundOpt, err := buildOutbound(d.server)
	if err != nil {
		return nil, err
	}
	if err := validateRuntimeFeatures(d.server); err != nil {
		return nil, err
	}

	outboundRegistry := minimalOutboundRegistry()
	ctx := box.Context(
		context.Background(),
		inbound.NewRegistry(),
		outboundRegistry,
		endpoint.NewRegistry(),
		minimalDNSTransportRegistry(),
		service.NewRegistry(),
	)

	opts := option.Options{
		Log:       &option.LogOptions{Disabled: true},
		Outbounds: []option.Outbound{outboundOpt},
		Route:     &option.RouteOptions{Final: outboundOpt.Tag},
	}

	logger.Proxy().Printf("[protocol] engine=embedded-singbox node=%s protocol=%s start host=%s:%d network=%s security=%s flow=%s sni=%s transport_service=%s", d.safeNode(), d.server.Protocol, d.server.Host, d.server.Port, d.server.Network, d.server.Security, d.server.Flow, safeTLSName(d.server), logger.Redact(d.server.ServiceName))
	b, err := box.New(box.Options{Options: opts, Context: ctx})
	if err != nil {
		return nil, fmt.Errorf("create embedded sing-box outbound (%s): %w", buildfeatures.Summary(), err)
	}
	if err := b.Start(); err != nil {
		_ = b.Close()
		return nil, fmt.Errorf("start embedded sing-box outbound: %w", err)
	}

	ob, ok := b.Outbound().Outbound(outboundOpt.Tag)
	if !ok {
		_ = b.Close()
		return nil, fmt.Errorf("embedded sing-box outbound %q not found", outboundOpt.Tag)
	}

	d.box = b
	d.outbound = ob
	d.started = true
	logger.Proxy().Printf("[protocol] engine=embedded-singbox node=%s protocol=%s started tag=%s", d.safeNode(), d.server.Protocol, outboundOpt.Tag)
	return d.outbound, nil
}

func validateRuntimeFeatures(server models.Server) error {
	if requiresUTLS(server) && !buildfeatures.WithUTLS {
		return fmt.Errorf("embedded sing-box outbound requires Go build tag with_utls for protocol=%s security=%s fingerprint=%t reality=%t (current %s); restart with: go run -tags \"%s\" .", server.Protocol, server.Security, server.Fingerprint != "", server.Security == "reality" || server.RealityPubKey != "", buildfeatures.Summary(), buildfeatures.TagsArg())
	}
	transport := strings.ToLower(strings.TrimSpace(server.Network))
	if transport == "grpc" && !buildfeatures.WithGRPC {
		return fmt.Errorf("embedded sing-box outbound requires Go build tag with_grpc for protocol=%s transport=grpc (current %s); restart with: go run -tags \"%s\" .", server.Protocol, buildfeatures.Summary(), buildfeatures.TagsArg())
	}
	if transport == "quic" && !buildfeatures.WithQUIC {
		return fmt.Errorf("embedded sing-box outbound requires Go build tag with_quic for protocol=%s transport=quic (current %s); restart with: go run -tags \"%s\" .", server.Protocol, buildfeatures.Summary(), buildfeatures.TagsArg())
	}
	return nil
}

func requiresUTLS(server models.Server) bool {
	return server.Fingerprint != "" || server.Security == "reality" || server.RealityPubKey != ""
}

func minimalOutboundRegistry() *outbound.Registry {
	registry := outbound.NewRegistry()
	shadowsocks.RegisterOutbound(registry)
	vmess.RegisterOutbound(registry)
	trojan.RegisterOutbound(registry)
	vless.RegisterOutbound(registry)
	hysteria2.RegisterOutbound(registry)
	anytls.RegisterOutbound(registry)
	socks.RegisterOutbound(registry)
	http.RegisterOutbound(registry)
	return registry
}

func minimalDNSTransportRegistry() *dns.TransportRegistry {
	registry := dns.NewTransportRegistry()
	local.RegisterTransport(registry)
	return registry
}

func (d *EmbeddedSingBoxDialer) safeNode() string {
	if d.server.ID != "" {
		return d.server.ID
	}
	return logger.SafeNodeName(d.server.Name)
}

func buildOutbound(server models.Server) (option.Outbound, error) {
	proto := normalizeProtocol(server.Protocol)
	tag := "selected"
	base := option.ServerOptions{Server: server.Host, ServerPort: uint16(server.Port)}

	switch proto {
	case "ss":
		if server.Method == "" {
			return option.Outbound{}, fmt.Errorf("shadowsocks method is required")
		}
		return option.Outbound{Type: C.TypeShadowsocks, Tag: tag, Options: &option.ShadowsocksOutboundOptions{
			ServerOptions: base,
			Method:        server.Method,
			Password:      server.Password,
			Network:       option.NetworkList("tcp\nudp"),
		}}, nil
	case "trojan":
		return option.Outbound{Type: C.TypeTrojan, Tag: tag, Options: &option.TrojanOutboundOptions{
			ServerOptions:               base,
			Password:                    server.Password,
			Network:                     option.NetworkList("tcp\nudp"),
			OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{TLS: tlsOptions(server, true)},
			Transport:                   transportOptions(server),
		}}, nil
	case "vmess":
		uuid := firstNonEmpty(server.Password, server.User)
		if uuid == "" {
			return option.Outbound{}, fmt.Errorf("vmess uuid is required")
		}
		security := server.Security
		if security == "" || security == "tls" {
			security = server.Method
		}
		if security == "" {
			security = "auto"
		}
		return option.Outbound{Type: C.TypeVMess, Tag: tag, Options: &option.VMessOutboundOptions{
			ServerOptions:               base,
			UUID:                        uuid,
			Security:                    security,
			Network:                     option.NetworkList("tcp\nudp"),
			OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{TLS: tlsOptions(server, server.TLS || server.Security == "tls")},
			Transport:                   transportOptions(server),
		}}, nil
	case "vless":
		uuid := firstNonEmpty(server.Password, server.User)
		if uuid == "" {
			return option.Outbound{}, fmt.Errorf("vless uuid is required")
		}
		return option.Outbound{Type: C.TypeVLESS, Tag: tag, Options: &option.VLESSOutboundOptions{
			ServerOptions:               base,
			UUID:                        uuid,
			Flow:                        server.Flow,
			Network:                     option.NetworkList("tcp\nudp"),
			OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{TLS: tlsOptions(server, server.TLS || server.Security == "tls" || server.Security == "reality")},
			Transport:                   transportOptions(server),
		}}, nil
	case "hysteria2":
		opts := &option.Hysteria2OutboundOptions{
			ServerOptions:               base,
			Password:                    server.Password,
			Network:                     option.NetworkList("tcp\nudp"),
			UpMbps:                      server.UpMbps,
			DownMbps:                    server.DownMbps,
			OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{TLS: tlsOptions(server, true)},
		}
		if server.Obfs != "" || server.ObfsPassword != "" {
			obfsType := server.Obfs
			if obfsType == "" {
				obfsType = "salamander"
			}
			opts.Obfs = &option.Hysteria2Obfs{Type: obfsType, Password: server.ObfsPassword}
		}
		return option.Outbound{Type: C.TypeHysteria2, Tag: tag, Options: opts}, nil
	case "anytls":
		return option.Outbound{Type: C.TypeAnyTLS, Tag: tag, Options: &option.AnyTLSOutboundOptions{
			ServerOptions:               base,
			Password:                    server.Password,
			OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{TLS: tlsOptions(server, true)},
		}}, nil
	case "socks5":
		return option.Outbound{Type: C.TypeSOCKS, Tag: tag, Options: &option.SOCKSOutboundOptions{
			ServerOptions: base,
			Version:       "5",
			Username:      server.User,
			Password:      server.Password,
			Network:       option.NetworkList("tcp\nudp"),
		}}, nil
	case "http":
		return option.Outbound{Type: C.TypeHTTP, Tag: tag, Options: &option.HTTPOutboundOptions{
			ServerOptions:               base,
			Username:                    server.User,
			Password:                    server.Password,
			OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{TLS: tlsOptions(server, server.TLS)},
		}}, nil
	default:
		return option.Outbound{}, fmt.Errorf("unsupported embedded protocol %q", server.Protocol)
	}
}

func safeTLSName(server models.Server) string {
	return logger.Redact(firstNonEmpty(server.HostHeader, server.Host))
}

func tlsOptions(server models.Server, enabled bool) *option.OutboundTLSOptions {
	if !enabled {
		return nil
	}
	serverName := firstNonEmpty(server.HostHeader, server.Host)
	opts := &option.OutboundTLSOptions{
		Enabled:    true,
		ServerName: serverName,
		Insecure:   server.SkipCert,
	}
	if len(server.ALPN) > 0 {
		opts.ALPN = badoption.Listable[string](server.ALPN)
	}
	if server.Fingerprint != "" {
		opts.UTLS = &option.OutboundUTLSOptions{Enabled: true, Fingerprint: server.Fingerprint}
	}
	if server.Security == "reality" || server.RealityPubKey != "" {
		opts.Reality = &option.OutboundRealityOptions{Enabled: true, PublicKey: server.RealityPubKey, ShortID: server.RealityShortID}
		if opts.UTLS == nil {
			opts.UTLS = &option.OutboundUTLSOptions{Enabled: true, Fingerprint: firstNonEmpty(server.Fingerprint, "chrome")}
		}
	}
	return opts
}

func transportOptions(server models.Server) *option.V2RayTransportOptions {
	network := strings.ToLower(strings.TrimSpace(server.Network))
	switch network {
	case "", "tcp":
		return nil
	case "ws", "websocket":
		opts := option.V2RayTransportOptions{Type: C.V2RayTransportTypeWebsocket}
		opts.WebsocketOptions.Path = server.Path
		if server.HostHeader != "" {
			opts.WebsocketOptions.Headers = badoption.HTTPHeader{"Host": badoption.Listable[string]{server.HostHeader}}
		}
		return &opts
	case "grpc":
		opts := option.V2RayTransportOptions{Type: C.V2RayTransportTypeGRPC}
		opts.GRPCOptions.ServiceName = server.ServiceName
		return &opts
	case "http", "h2":
		opts := option.V2RayTransportOptions{Type: C.V2RayTransportTypeHTTP}
		opts.HTTPOptions.Path = server.Path
		if server.HostHeader != "" {
			opts.HTTPOptions.Host = badoption.Listable[string]{server.HostHeader}
		}
		return &opts
	case "quic":
		return &option.V2RayTransportOptions{Type: C.V2RayTransportTypeQUIC}
	case "httpupgrade", "http-upgrade":
		opts := option.V2RayTransportOptions{Type: C.V2RayTransportTypeHTTPUpgrade}
		opts.HTTPUpgradeOptions.Path = server.Path
		opts.HTTPUpgradeOptions.Host = server.HostHeader
		return &opts
	default:
		logger.Proxy().Printf("[protocol] engine=embedded-singbox unknown transport=%s; using protocol default tcp", server.Network)
		return nil
	}
}

func normalizeProtocol(protocol string) string {
	switch strings.ToLower(strings.TrimSpace(protocol)) {
	case "hy2":
		return "hysteria2"
	case "shadowsocks":
		return "ss"
	case "socks":
		return "socks5"
	default:
		return strings.ToLower(strings.TrimSpace(protocol))
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

// BuildOutboundForTest exposes protocol mapping to package tests without
// leaking sing-box option types into the manager/router packages.
func BuildOutboundForTest(server models.Server) (string, any, error) {
	outboundOpt, err := buildOutbound(server)
	if err != nil {
		return "", nil, err
	}
	return outboundOpt.Type, outboundOpt.Options, nil
}
