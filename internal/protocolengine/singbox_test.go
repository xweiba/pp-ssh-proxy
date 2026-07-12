package protocolengine

import (
	"testing"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"

	"ssh-proxy/internal/models"
)

func TestBuildOutboundMappings(t *testing.T) {
	tests := []struct {
		name       string
		server     models.Server
		wantType   string
		assertOpts func(t *testing.T, opts any)
	}{
		{
			name:     "shadowsocks",
			server:   models.Server{Protocol: "ss", Host: "ss.example", Port: 8388, Method: "2022-blake3-aes-128-gcm", Password: "secret"},
			wantType: C.TypeShadowsocks,
			assertOpts: func(t *testing.T, opts any) {
				o := opts.(*option.ShadowsocksOutboundOptions)
				if o.Method != "2022-blake3-aes-128-gcm" || o.Password != "secret" || o.Server != "ss.example" || o.ServerPort != 8388 {
					t.Fatalf("unexpected shadowsocks options: %+v", o)
				}
			},
		},
		{
			name:     "trojan grpc tls",
			server:   models.Server{Protocol: "trojan", Host: "trojan.example", Port: 443, Password: "secret", Network: "grpc", ServiceName: "svc", HostHeader: "sni.example", TLS: true, ALPN: []string{"h2"}},
			wantType: C.TypeTrojan,
			assertOpts: func(t *testing.T, opts any) {
				o := opts.(*option.TrojanOutboundOptions)
				if o.Password != "secret" || o.Transport == nil || o.Transport.Type != C.V2RayTransportTypeGRPC || o.Transport.GRPCOptions.ServiceName != "svc" {
					t.Fatalf("unexpected trojan options: %+v", o)
				}
				if o.TLS == nil || !o.TLS.Enabled || o.TLS.ServerName != "sni.example" || len(o.TLS.ALPN) != 1 || o.TLS.ALPN[0] != "h2" {
					t.Fatalf("unexpected trojan tls options: %+v", o.TLS)
				}
			},
		},
		{
			name:     "vmess websocket tls",
			server:   models.Server{Protocol: "vmess", Host: "vmess.example", Port: 443, Password: "uuid-vmess", Method: "auto", Security: "tls", Network: "ws", Path: "/ws", HostHeader: "cdn.example", TLS: true},
			wantType: C.TypeVMess,
			assertOpts: func(t *testing.T, opts any) {
				o := opts.(*option.VMessOutboundOptions)
				if o.UUID != "uuid-vmess" || o.Security != "auto" || o.Transport == nil || o.Transport.Type != C.V2RayTransportTypeWebsocket || o.Transport.WebsocketOptions.Path != "/ws" {
					t.Fatalf("unexpected vmess options: %+v", o)
				}
				if got := o.Transport.WebsocketOptions.Headers["Host"]; len(got) != 1 || got[0] != "cdn.example" {
					t.Fatalf("unexpected vmess websocket host header: %+v", o.Transport.WebsocketOptions.Headers)
				}
			},
		},
		{
			name:     "vless reality vision",
			server:   models.Server{Protocol: "vless", Host: "vless.example", Port: 443, Password: "uuid-vless", Flow: "xtls-rprx-vision", Security: "reality", Fingerprint: "chrome", HostHeader: "www.example.com", RealityPubKey: "pubkey", RealityShortID: "shortid"},
			wantType: C.TypeVLESS,
			assertOpts: func(t *testing.T, opts any) {
				o := opts.(*option.VLESSOutboundOptions)
				if o.UUID != "uuid-vless" || o.Flow != "xtls-rprx-vision" {
					t.Fatalf("unexpected vless options: %+v", o)
				}
				if o.TLS == nil || o.TLS.Reality == nil || !o.TLS.Reality.Enabled || o.TLS.Reality.PublicKey != "pubkey" || o.TLS.Reality.ShortID != "shortid" {
					t.Fatalf("unexpected vless reality options: %+v", o.TLS)
				}
				if o.TLS.UTLS == nil || o.TLS.UTLS.Fingerprint != "chrome" {
					t.Fatalf("unexpected vless utls options: %+v", o.TLS.UTLS)
				}
			},
		},
		{
			name:     "vmess quic transport",
			server:   models.Server{Protocol: "vmess", Host: "vmess-quic.example", Port: 443, Password: "uuid-vmess", Security: "tls", Network: "quic", TLS: true},
			wantType: C.TypeVMess,
			assertOpts: func(t *testing.T, opts any) {
				o := opts.(*option.VMessOutboundOptions)
				if o.Transport == nil || o.Transport.Type != C.V2RayTransportTypeQUIC {
					t.Fatalf("unexpected vmess quic transport: %+v", o.Transport)
				}
			},
		},
		{
			name:     "hysteria2 obfs bandwidth",
			server:   models.Server{Protocol: "hy2", Host: "hy2.example", Port: 443, Password: "secret", HostHeader: "hy2.sni", Obfs: "salamander", ObfsPassword: "obfs-secret", UpMbps: 50, DownMbps: 100},
			wantType: C.TypeHysteria2,
			assertOpts: func(t *testing.T, opts any) {
				o := opts.(*option.Hysteria2OutboundOptions)
				if o.Password != "secret" || o.UpMbps != 50 || o.DownMbps != 100 || o.Obfs == nil || o.Obfs.Password != "obfs-secret" {
					t.Fatalf("unexpected hysteria2 options: %+v", o)
				}
			},
		},
		{
			name:     "anytls",
			server:   models.Server{Protocol: "anytls", Host: "anytls.example", Port: 443, Password: "secret", HostHeader: "anytls.sni"},
			wantType: C.TypeAnyTLS,
			assertOpts: func(t *testing.T, opts any) {
				o := opts.(*option.AnyTLSOutboundOptions)
				if o.Password != "secret" || o.TLS == nil || !o.TLS.Enabled || o.TLS.ServerName != "anytls.sni" {
					t.Fatalf("unexpected anytls options: %+v", o)
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotType, gotOpts, err := BuildOutboundForTest(tc.server)
			if err != nil {
				t.Fatalf("BuildOutboundForTest returned error: %v", err)
			}
			if gotType != tc.wantType {
				t.Fatalf("type = %q, want %q", gotType, tc.wantType)
			}
			tc.assertOpts(t, gotOpts)
		})
	}
}

func TestBuildOutboundRejectsMissingRequiredFields(t *testing.T) {
	if _, _, err := BuildOutboundForTest(models.Server{Protocol: "ss", Host: "ss.example", Port: 8388, Password: "secret"}); err == nil {
		t.Fatal("expected shadowsocks without method to fail")
	}
	if _, _, err := BuildOutboundForTest(models.Server{Protocol: "vless", Host: "vless.example", Port: 443}); err == nil {
		t.Fatal("expected vless without uuid/password to fail")
	}
	if _, err := NewEmbeddedSingBoxDialer(models.Server{Protocol: "ssr", Host: "ssr.example", Port: 443}); err == nil {
		t.Fatal("expected unsupported protocol to fail")
	}
}

func TestRequiresUTLSForRealityAndFingerprintNodes(t *testing.T) {
	cases := []models.Server{
		{Protocol: "vless", Security: "reality"},
		{Protocol: "vless", RealityPubKey: "pub"},
		{Protocol: "trojan", Fingerprint: "chrome"},
	}
	for _, server := range cases {
		if !requiresUTLS(server) {
			t.Fatalf("expected requiresUTLS(%+v) to be true", server)
		}
	}
	if requiresUTLS(models.Server{Protocol: "vless", Security: "tls"}) {
		t.Fatal("plain tls without fingerprint/reality should not require uTLS")
	}
}
