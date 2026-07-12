# Protocol Build Tags

> sing-box optional Go build tag policy for the embedded protocol engine.

## Default protocol runtime tags

The app owns routing and uses embedded sing-box only to execute the single selected non-SSH node. Default builds must include exactly these protocol runtime tags unless the supported protocol matrix changes:

```text
with_utls,with_grpc,with_quic
```

Reasons:

- `with_utls`: required by uTLS fingerprints, VLESS Reality, and VLESS Vision/uTLS code paths. Without it, Reality nodes fail at runtime with an explicit `rebuild with -tags with_utls` error.
- `with_grpc`: enables full V2Ray gRPC transport for Trojan/VLESS/VMess gRPC nodes. Without it sing-box falls back to grpc-lite, which is not complete enough for broad subscription compatibility.
- `with_quic`: enables V2Ray QUIC transport registration and QUIC-backed protocol/runtime pieces needed for complete QUIC transport coverage. In this project, `internal/protocolengine/quic_transport_with_quic.go` side-effect imports `transport/v2rayquic` because the app uses a minimal registry instead of sing-box `include.Context`.

## Tags intentionally not enabled by default

Do not enable every sing-box `with_*` tag blindly. As of sing-box `v1.13.14`:

- `with_ech` is deprecated and intentionally breaks the build; ECH moved to stdlib support.
- `with_reality_server` is deprecated and intentionally breaks the build; Reality server support was merged into `with_utls`.
- `with_clash_api`, `with_v2ray_api`, `with_acme`, `with_dhcp`, `with_ccm`, `with_ocm`, and `with_tailscale` are service/API/TUN features, not needed for app-owned single-outbound proxy execution.
- `with_naive_outbound` should be enabled only when NaiveProxy parser/model/engine support is implemented and registered.
- `with_wireguard` and `with_gvisor` should be enabled only when WireGuard endpoint parser/model/engine support is implemented; WireGuard outbound was removed upstream and endpoint execution needs a separate routing model.

## Code contracts

- `internal/buildfeatures.ProtocolRuntimeTags` is the canonical tag list.
- `Makefile`, release workflow, README, runtime startup logs, and `/api/version` must stay in sync with `ProtocolRuntimeTags`.
- Runtime validation in `internal/protocolengine` should fail early with an actionable rebuild command when a selected node needs a missing tag.
- If adding a new protocol tag, add both tagged and untagged feature files/tests so diagnostics work in developer builds.
