# Fix subscription observability, filtering, app-owned routing, and embedded protocol execution

## Goal

Make subscription import behavior observable and diagnosable, fix subscription list visibility, add node-name filtering, remove pre-import subscription naming, support post-import subscription rename, and enforce app-owned smart routing where SSH stays native and non-SSH proxy protocols execute through true embedded sing-box/core per selected node.

## Background / Confirmed Facts

- User reports subscription import click appears to do nothing: it is unclear whether import succeeded or failed.
- User reports nodes appear after import, but the newly imported subscription is not visible on the subscription management page.
- User wants the subscription import name input removed; subscription name should be modified after import.
- User wants detailed persistent file logs for import, routing, and protocol execution diagnostics.
- User reports long subscription imports eventually show `signal is aborted without reason`; user explicitly does **not** want async/background import now and prefers logging/debugging first.
- User wants subscription management to filter out nodes by name.
- User wants this app to own smart routing decisions; protocol execution must only execute the single node chosen by the app.
- User wants complete non-fake support for Shadowsocks, Trojan, VMess, VLESS, Hysteria2, and AnyTLS where possible via embedded sing-box/core.
- GPL impact is accepted, but external sing-box fallback is not allowed, including per-node external processes.

## Code Evidence

- `web/src/api/client.ts:26-29` wraps all API calls with a 30 second `AbortController` timeout.
- `internal/subscription/parser.go:39` sets subscription HTTP client timeout to 15 seconds.
- `web/src/pages/Subscriptions.tsx:15-23` shows import status only for the final API result and then calls `fetchSubs()`; errors are shown but intermediate steps are invisible.
- `web/src/pages/Subscriptions.tsx:42-47` includes a `subName` input in the import form.
- `internal/api/handler_subscription.go:51-60` creates a subscription ID/name only when URL is present.
- `internal/api/handler_subscription.go:108-111` saves a subscription record after node import via `subscription.SaveSub(...)`; save failures need explicit logging/response.
- `internal/router/router.go:173-180` tries direct routing before proxy nodes, which may conflict with user expectations for app-owned proxy routing.
- `internal/router/pool.go:43-46` has `SSDialer.Dial` direct-dialing the destination instead of speaking Shadowsocks.
- `internal/router/pool.go:48-51` has `SOCKS5Upstream.Dial` direct-dialing the destination instead of connecting through an upstream proxy.
- `internal/router/pool.go:53-90` has `SingBoxUpstream` that connects to one local sing-box SOCKS endpoint; current manager setup does not guarantee app-selected per-node execution.
- `internal/manager/manager.go:56-75` starts sing-box with all non-SSH nodes and adds a single `singbox` pool node, blurring app-defined routing vs sing-box-selected outbound behavior.
- `internal/manager/manager.go:153-156` maps `vmess` to `TrojanDialer`, which is incorrect and must be removed.

## Approved Test Subscription Evidence

- User-approved test subscription URL: `https://blogzone.me/link/EJ4tfIn4DDVuAV2B?clash=1`.
- Fetched on 2026-07-12 as Clash YAML: 638,769 bytes, 158 proxies.
- Parsed protocol distribution from the live fixture: `vless` 109, `trojan` 32, `hysteria2` 5, `anytls` 12.
- Observed VLESS nodes are TCP + TLS + Reality + `xtls-rprx-vision`.
- Observed Trojan nodes use gRPC transport.
- Observed node-name filter candidates: subscription metadata (`剩余`, `流量`), temporarily unavailable nodes (`将在`, `恢复`), and test nodes (`test`).
- The raw subscription content must not be committed to the repository.

## Requirements

### R1. Persistent detailed logging

- Add persistent backend file logs for subscription import/refresh, smart routing, and protocol engine execution.
- Logs must include enough detail to answer: request received, fetch started/completed, parse started/completed, node count, protocol distribution, filter results, import/update counts, subscription record save success/failure, config save success/failure, selected route/node, protocol engine selected, dial success/failure, durations, and full errors.
- Logs must be easy for the user to find, either from startup logs, UI/API response, or a documented path.
- Logs must redact sensitive values: full subscription tokens, UUIDs/passwords, private keys, and auth credentials.

### R2. Subscription import UI feedback

- The UI must clearly show success or failure after clicking import.
- Failure messages must not be silently swallowed.
- Existing synchronous request model remains for now; do not convert import to asynchronous jobs in this task.
- Long import failures must produce actionable UI/API errors and detailed logs rather than only `signal is aborted without reason`.

### R3. Subscription list correctness and post-import rename

- After successful URL import, the subscription management page must show the imported subscription record.
- If nodes are saved but subscription record save fails, the backend must log and return a clear error instead of appearing successful.
- Remove the subscription name input from the import form.
- Derive subscription name automatically during import.
- Support modifying/renaming a subscription after import.

### R4. Name-based node filtering

- Add subscription import/refresh configuration to filter out imported nodes by node name.
- Matching semantics: case-insensitive contains blacklist, one keyword per line; if a node name contains any keyword, it is filtered out.
- Default filter keywords, confirmed by the user: `剩余`, `流量`, `将在`, `恢复`, `过期`, `到期`, `失效`, `不可用`, `维护`, `官网`, `订阅`, `公告`, `客服`, `test`, `测试`.
- Do **not** include `IPv6` in default keywords because IPv6 nodes may be valid depending on the user network.
- The filter must apply during import and refresh.
- The UI must report how many nodes were filtered.
- Logs must include filtered node names and matched keyword.

### R5. App-owned smart routing

- The app must own route selection.
- SmartRouter selects one concrete node for each request.
- Protocol execution engines only execute the selected node; they must not receive all nodes or choose routes internally.
- Direct route behavior must be reviewed so it does not unexpectedly bypass proxy routing intent.

### R6. Embedded protocol execution

- SSH and SSH-chain stay native.
- All non-SSH supported proxy protocols use true embedded sing-box/core per selected node: `ss`, `trojan`, `vmess`, `vless`, `hysteria2`, `anytls`, and similar sing-box-supported non-SSH subscription protocols.
- Do not expose engine switching in the UI now; use the best default implementation.
- Keep an internal engine abstraction so future switching/replacement remains possible without rewriting SmartRouter.
- External sing-box fallback is forbidden, including per-node external processes.
- Fake direct dialing and wrong protocol mapping are forbidden: remove fake `SSDialer` behavior and remove VMess-to-Trojan mapping.
- If a node/variant cannot yet be represented by true embedded sing-box/core, return an explicit unsupported/not-implemented error and log the node protocol/transport/security details.

### R7. Protocol compatibility baseline

- Use the approved live subscription for parser/log/filter smoke validation without committing raw content.
- First-release real-node smoke baseline: at least one node per observed protocol family from the approved subscription must import, save, be selected by SmartRouter, and attempt connection through embedded execution: VLESS Reality/Vision, Trojan gRPC, Hysteria2, and AnyTLS.
- Shadowsocks and VMess remain required target protocols even though they were not present in the approved test subscription; use fixtures or separate test nodes when available.
- Other uncovered variants must not be presented as silently working; they must either map to sing-box/core config or produce explicit unsupported errors.

## Decisions

- D1. Node name filtering uses a case-insensitive contains blacklist, one keyword per line.
- D2. Default filter keywords are `剩余`, `流量`, `将在`, `恢复`, `过期`, `到期`, `失效`, `不可用`, `维护`, `官网`, `订阅`, `公告`, `客服`, `test`, `测试`; `IPv6` is not default-filtered.
- D3. No async/background import in this task.
- D4. GPL impact is acceptable.
- D5. Engine switching is not user-facing now; implement one best default while keeping internal abstraction.
- D6. SSH/SSH-chain stay native; all non-SSH proxy protocols use true embedded sing-box/core per selected node.
- D7. External sing-box fallback is not allowed, even per-node; do not start external sing-box processes.
- D8. Protocol support target includes Shadowsocks, Trojan, VMess, VLESS, Hysteria2, and AnyTLS. Partial/fake implementations must be removed or clearly rejected.
- D9. The approved live subscription may be used for validation; raw subscription contents must not be committed.

## Out of Scope For Now

- Converting subscription import to async/background jobs.
- Full security hardening of all API routes, unless required for touched endpoints.
- Large UI redesign unrelated to subscription import/manage flow.
- User-facing protocol engine selection UI.
- External sing-box process fallback.

## Acceptance Criteria

- [ ] Importing a subscription writes detailed backend log entries to a persistent file with a discoverable path.
- [ ] Logs redact sensitive subscription and credential data.
- [ ] If subscription import succeeds, the subscription page shows the subscription after refresh.
- [ ] If subscription record saving fails, the API returns an error and logs the failure.
- [ ] The import form no longer asks for a subscription name before import.
- [ ] A subscription can be renamed/modified after import.
- [ ] Subscription import and refresh support default and user-configured name filters.
- [ ] The UI displays import result counts including parsed, created/imported, updated, and filtered nodes.
- [ ] Long import failures produce actionable error messages/logs rather than an unexplained silent no-op.
- [ ] SmartRouter owns route selection and protocol execution only handles the selected node.
- [ ] SSH/SSH-chain remain native.
- [ ] Non-SSH nodes are executed through true embedded sing-box/core or explicitly fail as unsupported/not implemented; no external sing-box process is started.
- [ ] Fake `ss` direct dialing and VMess-to-Trojan mapping are removed.
- [ ] The approved test subscription can be imported for parser/log/filter validation without persisting raw subscription content into the repository.
- [ ] The approved test subscription's observed protocols (`vless`, `trojan`, `hysteria2`, `anytls`) are represented in parser/engine validation.
- [ ] Validation commands are documented and run before completion where the local environment supports them.
