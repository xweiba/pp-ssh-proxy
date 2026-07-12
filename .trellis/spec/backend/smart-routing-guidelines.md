# Smart Routing Guidelines

> Contracts for app-owned routing, connection telemetry, and background probes.

## Route trace probe telemetry

`router.ProbeTrace` is part of the API/UI contract. In addition to `status`, `nodeCount`, `completedCount`, best-node fields, and timestamps, it must expose:

- `failedCount`: number of probe candidates that failed in the current batch.
- `lastError`: most recent probe failure reason, for diagnosing all-failed batches in the route graph/log UI.
- `nodes`: per-node probe results. Each item must include node id, node name, protocol, status (`pending`/`running`/`success`/`failed`), latency when finished, timestamps, and error text on failure.

When a background batch finishes with no successful node, set `status` to `failed` instead of `completed`. A completed batch with at least one success keeps `status=completed` and records `bestNode`, `bestName`, and `bestLatency`.


## Same-domain background probe cooldown

`DomainProbeCooldown` applies only after a background probe batch finds at least one successful node and records a best-node result for that domain. During that window, new same-domain requests may reuse the recent successful probe trace/cache instead of starting another full batch.

If a background probe batch completes with every candidate failed, it must remain visible in telemetry as `status=failed`, but it must not write `lastProbe` or any same-domain cooldown/reuse marker. The next request for the same normalized domain should be allowed to start a fresh background probe immediately, unless a probe for that domain is already running. Node-level per-domain cooldown still applies independently after the configured failure threshold, so nodes in the blackhole remain excluded until their cooldown expires.

An empty candidate batch (`status=empty`) also must not start a same-domain probe cooldown because no usable best-node result was produced.

## Connection monitor semantics

Connection telemetry uses upload/download from the browser perspective:

- `speedIn` / `bytesIn`: remote-to-browser download.
- `speedOut` / `bytesOut`: browser-to-remote upload.
- UI should display live speed and session totals as combined down/up pairs to avoid ambiguity.
- `latency` is the last finished request/session processing time. The connection monitor must not substitute the current active duration into the “latest processing latency” field; if no request/session has finished yet, show an explicit pending/empty value instead.

## Domain-key and health selection contract

Domain route state is keyed by the full normalized hostname returned by `router.NormalizeDomain`. Do not collapse `www.youtube.com`, `m.youtube.com`, and `youtube.com` into a registrable/root domain; each hostname can have different reachability, cache, rule, and cooldown state.

Direct-route failures are also keyed by the full hostname. A direct dial error, direct timeout that loses the UX window to a proxy, or direct session that finishes without response data must call `recordDirectFailure` and place only that full hostname into `directCooldown`. A later request for the same hostname must emit a route-trace step with `stage=direct` and `status=cooldown` and skip direct testing until the cooldown expires.

Proxy node health must be based on data-bearing evidence:

- A TCP/proxy dial success is provisional only; it must not be treated as final route success until `ReportSessionResult` observes `bytesIn > 0` and no known `HTTPStatus >= 400`.
- For foreground successful sessions, store the completed session duration as node/domain latency. Do not store embedded engine dial latency as route health because in-process sing-box hand-off can be microseconds and can pollute global fastest-node fallback.
- Cross-domain/global fallback must ignore health entries with `DownloadBytes <= 0`. Those entries only prove a TCP tunnel opened somewhere, not that the node can return response data for a new HTTPS domain.

### Good/Base/Bad cases

- Good: `www.youtube.com` direct dial times out, proxy wins, then the next `www.youtube.com` request skips direct and uses a cached/probed proxy candidate.
- Base: `api.x.com` has a best node; `x.com` starts with its own policy because full-domain cache state does not leak.
- Bad: a TCP-only probe to `api.example.com:32880` records zero bytes and then becomes the global fastest candidate for `x.com`.

### Tests Required

- Direct timeout/proxy win enters full-hostname direct cooldown and the next same-hostname request traces a direct cooldown skip.
- Cached/probed best node is reused for the same full hostname and does not leak to sibling/root hostnames.
- Global fallback ignores zero-download health and chooses a node with real response bytes.
- Foreground successful session health stores completed session duration instead of proxy dial latency.

## Background probe speed and load-balancing contract

Background probes for HTTPS hostnames must attempt a TLS + HTTP/1.1 GET through each candidate node and read response data (up to the implementation cap) so the probe records both latency and download speed. `SpeedProbeMinBytes` defaults to 50 KiB; below that threshold, speed is too noisy and latency remains the primary ranking signal.

Selection rules:

- Same-domain candidates with `DownloadBytes >= SpeedProbeMinBytes` are ranked by effective download speed first, then latency.
- If no same-domain measurement exists, cross-domain fallback may use only data-bearing measurements and should prefer observed download speed for large responses (`global_speed_best`) instead of low local dial latency.
- Load balancing may round-robin among several fast same-domain nodes. The current implementation treats nodes within 75% of the best effective Mbps as eligible for large-response balancing; same-domain stickiness is used only when there is one known usable node or load balancing is disabled.
- Background probes are capped by both global concurrency and per-domain concurrency so one large domain batch cannot consume every probe worker.

### Wrong vs Correct

#### Wrong

```go
// Wrong: this measures only local protocol-engine hand-off and can make a
// stalled node look globally fastest.
r.recordNodeSuccessMetrics(domainKey, node, proxyDialLatency, speed, bytesIn)
```

#### Correct

```go
// Correct: route health reflects the completed data-bearing session.
r.recordNodeSuccessMetrics(domainKey, node, sessionDuration, speed, bytesIn)
```
