# Design: subscription observability, filtering, app-owned routing, and protocol engine

## Scope

This task fixes subscription import observability/correctness and defines the routing/protocol execution boundary needed for complete protocol support.

Confirmed product decisions:

- Subscription import remains synchronous for now; do not convert to background jobs in this task.
- Subscription import must write detailed persistent file logs.
- Import form must not ask for subscription name before import.
- Support post-import subscription rename/edit.
- Node-name filtering uses a case-insensitive contains blacklist, one keyword per line.
- SmartRouter owns route selection.
- Protocol execution should use one best implementation now, with no user-facing engine switch: SSH/SSH-chain stay native; all non-SSH protocols use embedded sing-box/core per selected node.
- The internal design should still keep an engine abstraction so future switching can be added without rewriting SmartRouter.
- GPL impact is accepted.
- Complete protocol target: Shadowsocks, Trojan, VMess, VLESS, Hysteria2. Fake direct dialing or wrong protocol mapping is not acceptable.

## Current code problems

- `web/src/api/client.ts:26-29` aborts API calls after 30s, which can surface as `signal is aborted without reason` during long imports.
- `internal/subscription/parser.go:39` uses a 15s HTTP client timeout for subscription fetching.
- `web/src/pages/Subscriptions.tsx:42-47` asks for a subscription name before import; user wants this removed.
- `internal/api/handler_subscription.go:108-111` saves the subscription record after node import; failures need explicit logging/response.
- `internal/router/router.go:173-180` tries direct before proxy nodes, which can bypass app-owned proxy routing intent.
- `internal/router/pool.go` contains fake implementations:
  - `SSDialer.Dial` direct-dials the destination instead of Shadowsocks.
  - `SOCKS5Upstream.Dial` direct-dials the destination instead of the upstream proxy.
- `internal/manager/manager.go:153-156` maps `vmess` to `TrojanDialer`, which is incorrect.
- `internal/manager/manager.go:56-75` starts sing-box with all non-SSH nodes and exposes one `singbox` pool node, blurring app-owned routing vs sing-box-owned outbound selection.

## Subscription import design

### Logging

Add a backend file logger for operational diagnostics. Suggested path:

- config dir: existing `~/.pp-proxy/`
- log file: `~/.pp-proxy/logs/app.log` or `~/.pp-proxy/logs/subscription.log`

Each import/refresh should get a correlation/import ID. Log at least:

- request received: URL hash or redacted URL, manual import vs refresh
- fetch start/end: duration, byte size, HTTP status if available
- parse start/end: format detected, total parsed nodes, parse errors
- filter step: keywords, filtered count, filtered node name + matched keyword
- save nodes: created/updated/stale counts
- save subscription record: success/failure with error
- config save: success/failure with error
- response summary returned to UI

Errors returned to UI should include a concise message; detailed stack/context stays in logs.

### Import UI feedback

Remove the pre-import subscription name field. The backend derives a name from:

1. subscription metadata/header if present,
2. URL host/path fallback,
3. deterministic generated name from URL hash.

The import response should include counts:

```json
{
  "ok": true,
  "subscriptionId": "...",
  "subscriptionName": "...",
  "created": 10,
  "updated": 5,
  "filtered": 2,
  "totalParsed": 17,
  "logPath": "~/.pp-proxy/logs/subscription.log"
}
```

### Node-name filter

Add subscription-level or global subscription import config. Minimal data shape can be global first:

```go
type SubscriptionConfig struct {
    ExcludeNameKeywords []string `json:"excludeNameKeywords"`
}
```

Matching semantics:

- trim blank lines
- case-insensitive contains
- if any keyword matches node name, skip that node
- log node name and matched keyword
- report filtered count in API/UI

## Routing and protocol engine design

### Invariant

The app owns routing. Protocol engines only execute one selected node.

```text
local SOCKS/HTTP request
  -> SmartRouter chooses a node
  -> selected node's Dialer connects to destination
  -> protocol engine executes only that node
```

No engine may receive all nodes and make route decisions internally. External sing-box fallback is forbidden, including per-node external processes; non-SSH protocols must use true embedded sing-box/core integration.

### Internal engine abstraction

Even though no user-facing switch is needed now, keep an internal boundary:

```go
type OutboundEngine interface {
    Name() string
    Supports(node models.Server) SupportResult
    NewDialer(node models.Server) (router.Dialer, error)
}
```

Best default engine:

- SSH/SSH-chain: keep existing native SSH chain implementation.
- All non-SSH protocols (`ss`, `trojan`, `vmess`, `vless`, `hysteria2`, `anytls`, etc.): use `embedded-singbox` or sing-box core/library integration, because GPL is accepted and it is the most complete single implementation path for Shadowsocks/Trojan/VMess/VLESS/Hysteria2/AnyTLS.

Fallback / future engines should remain possible but not exposed now:

- `native`: SSH and simple/lightweight protocol implementations.
- `xray`: future alternative for VMess/VLESS/Trojan/Reality if needed.

### Required behavior changes

- Remove fake `SSDialer` direct dialing.
- Remove `vmess -> TrojanDialer` mapping.
- Remove or isolate the current all-nodes `singbox` pool behavior from SmartRouter's default node list.
- If a node cannot be represented by the chosen engine, return an explicit unsupported error and log why.
- Preserve SSH native chain support.

### Protocol data model

`models.Server` likely needs more fields to preserve subscription variants instead of losing data during parse/import. Candidate additions:

```go
type Server struct {
    // existing fields...
    Fingerprint string   `json:"fingerprint,omitempty"`
    ALPN        []string `json:"alpn,omitempty"`
    Flow        string   `json:"flow,omitempty"`
    Security    string   `json:"security,omitempty"`
    Host        string   `json:"host"`
    HostHeader  string   `json:"hostHeader,omitempty"`
    Path        string   `json:"path,omitempty"`
    ServiceName string   `json:"serviceName,omitempty"`
    Mode        string   `json:"mode,omitempty"`
    Obfs        string   `json:"obfs,omitempty"`
    ObfsPassword string  `json:"obfsPassword,omitempty"`
    UpMbps      int      `json:"upMbps,omitempty"`
    DownMbps    int      `json:"downMbps,omitempty"`
}
```

Parser/import work must avoid discarding fields required by sing-box/core configs.

## Approved test subscription fixture

User approved this live Clash YAML subscription for development/testing:

`https://blogzone.me/link/EJ4tfIn4DDVuAV2B?clash=1`

Observed on 2026-07-12:

- 158 proxies total
- `vless`: 109, all observed as TCP + TLS + Reality + `xtls-rprx-vision`
- `trojan`: 32, observed as gRPC transport
- `hysteria2`: 5
- `anytls`: 12

Do not commit the raw subscription content. Store only sanitized summaries/fixtures if needed.

Default filter keywords derived from this fixture:

```text
剩余
流量
将在
恢复
过期
到期
失效
不可用
维护
官网
订阅
公告
客服
test
测试
```

`IPv6` appeared in many node names but should not be filtered by default because these can be legitimate nodes. If the user wants to exclude IPv6 nodes, they can add `IPv6` manually later.

## Validation strategy

Local automated validation:

- frontend build/lint where available
- Go tests/build where Go is available
- unit tests for name filtering and parser field preservation
- unit tests ensuring fake direct dialers are not used for `ss`, `vmess`, `vless`, `trojan`, `hysteria2`

Protocol completeness validation requires real or fixture-backed nodes/configs:

- Shadowsocks: common AEAD and 2022 methods if expected
- Trojan: TCP/TLS plus WS/gRPC if subscription parser supports them
- VMess: AEAD TCP/WS/gRPC/TLS common subscription variants
- VLESS: TLS, Reality, Vision, WS/gRPC where applicable
- Hysteria2: QUIC/password auth/obfs/UDP where applicable

## Risks

- Embedded sing-box core may not expose a stable one-shot `Dialer` API; integration may require building an internal adapter around sing-box outbound lifecycle.
- Full protocol compatibility is too large to honestly verify without real test nodes or recorded fixtures.
- `go.mod` currently says `go 1.26.4`; local environment previously lacked `go`, so backend verification may be blocked until Go toolchain is available.
- Adding GPL dependencies changes redistribution/license obligations.
