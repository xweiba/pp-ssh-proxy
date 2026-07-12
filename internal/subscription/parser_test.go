package subscription

import "testing"

func TestParseClashPreservesProtocolFields(t *testing.T) {
	raw := `proxies:
  - name: vless reality vision
    type: vless
    server: vless.example
    port: 443
    uuid: uuid-vless
    network: tcp
    tls: true
    servername: www.example.com
    flow: xtls-rprx-vision
    security: reality
    client-fingerprint: chrome
    reality-opts:
      public-key: reality-public-key
      short-id: 0123456789abcdef
  - name: trojan grpc
    type: trojan
    server: trojan.example
    port: 443
    password: trojan-secret
    network: grpc
    sni: trojan.sni
    alpn: [h2]
    grpc-opts:
      grpc-service-name: trojan-service
      grpc-mode: gun
  - name: hysteria2 salamander
    type: hysteria2
    server: hy2.example
    port: 443
    password: hy2-secret
    sni: hy2.sni
    obfs: salamander
    obfs-password: obfs-secret
    upmbps: 25
    downmbps: 100
  - name: shadowsocks 2022
    type: ss
    server: ss.example
    port: 8388
    cipher: 2022-blake3-aes-128-gcm
    password: ss-secret
  - name: anytls tls
    type: anytls
    server: anytls.example
    port: 443
    password: anytls-secret
    sni: anytls.sni
`

	servers, err := Parse(raw)
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}
	if len(servers) != 5 {
		t.Fatalf("len(servers) = %d, want 5", len(servers))
	}
	byProtocol := map[string]int{}
	for _, server := range servers {
		byProtocol[server.Protocol]++
		switch server.Name {
		case "vless reality vision":
			if server.Password != "uuid-vless" || server.Flow != "xtls-rprx-vision" || server.Security != "reality" || server.Fingerprint != "chrome" || server.HostHeader != "www.example.com" || server.RealityPubKey != "reality-public-key" || server.RealityShortID != "0123456789abcdef" || !server.TLS {
				t.Fatalf("unexpected vless server: %+v", server)
			}
		case "trojan grpc":
			if server.Password != "trojan-secret" || server.Network != "grpc" || server.ServiceName != "trojan-service" || server.Mode != "gun" || server.HostHeader != "trojan.sni" || len(server.ALPN) != 1 || server.ALPN[0] != "h2" {
				t.Fatalf("unexpected trojan server: %+v", server)
			}
		case "hysteria2 salamander":
			if server.Protocol != "hysteria2" || server.Password != "hy2-secret" || server.HostHeader != "hy2.sni" || server.Obfs != "salamander" || server.ObfsPassword != "obfs-secret" || server.UpMbps != 25 || server.DownMbps != 100 {
				t.Fatalf("unexpected hysteria2 server: %+v", server)
			}
		case "shadowsocks 2022":
			if server.Protocol != "ss" || server.Method != "2022-blake3-aes-128-gcm" || server.Password != "ss-secret" {
				t.Fatalf("unexpected shadowsocks server: %+v", server)
			}
		case "anytls tls":
			if server.Protocol != "anytls" || server.Password != "anytls-secret" || server.HostHeader != "anytls.sni" {
				t.Fatalf("unexpected anytls server: %+v", server)
			}
		}
	}
	for _, protocol := range []string{"vless", "trojan", "hysteria2", "ss", "anytls"} {
		if byProtocol[protocol] != 1 {
			t.Fatalf("protocol %s count = %d, want 1", protocol, byProtocol[protocol])
		}
	}
}
