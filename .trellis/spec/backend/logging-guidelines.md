# Logging Guidelines

> How logging is done in this project.

---

## Overview

Backend operational logs use the standard library `log.Logger` instances from
`internal/logger`. Logs are persistent files under the app config directory:

- `~/.pp-proxy/logs/app.log` — API/server lifecycle and middleware errors
- `~/.pp-proxy/logs/subscription.log` — subscription import/refresh pipeline
- `~/.pp-proxy/logs/proxy.log` — smart routing and protocol-engine execution

Call `logger.Init()` once at process startup before serving requests. Package
code should use `logger.App()`, `logger.Subscription()`, or `logger.Proxy()`;
do not open ad-hoc log files unless it is an opt-in diagnostic tool such as
`cmd/sub-smoke` writing `proxy-smoke.log`.

Runtime data paths must derive from `internal/config.Dir()` or
`internal/config.FilePath(...)`. Do not hard-code the app directory in backend
packages; the current unpublished default is `~/.pp-proxy` and there is no
legacy app-directory migration path.

---

## Log Levels

The current convention is component-prefixed line logging, not leveled logging:

- `[api]` for request/middleware events
- `[subscription]` for import/refresh/fetch/parse/filter/save events
- `[router]` for app-owned route attempts and selections
- `[protocol]` for embedded protocol engine start/dial/close outcomes
- `[smoke]`, `[node]`, `[target]` for opt-in live smoke diagnostics

Include failures in the same component log with `error=<full error>`.

---

## Structured Logging

Use stable `key=value` fields so a user can grep logs. Include a correlation ID
where a flow spans multiple steps.

### Subscription import/refresh contract

Required fields by stage:

- request: `id`, redacted URL, import vs refresh
- fetch: duration, bytes/status where available
- parse: total parsed count and protocol distribution
- filter: keyword list count, filtered count, filtered node names + matched keyword
- save: created/updated/stale/kept counts and save errors
- response: subscription ID/name, counts, `logPath`

### Routing/protocol contract

- SmartRouter chooses the node. Protocol engines receive exactly one selected
  node and must not receive the whole pool.
- Router log lines include `domain`, `node`, `name`, `protocol`, and result.
- Embedded sing-box log lines include node ID/name, protocol, endpoint,
  transport/security/flow, redacted SNI/service name, destination, duration,
  and error.
- Dialers that can honor cancellation should implement:

```go
type contextDialer interface {
    DialContext(ctx context.Context, network, addr string) (net.Conn, error)
}
```

`SmartRouter` should prefer `DialContext` so timeouts cancel embedded engine
handshakes instead of only timing out a wrapper goroutine.

---

## What to Log

- Backend startup log directory path.
- API failures that are returned to the UI.
- Subscription fetch/parse/filter/save stages and counts.
- Node-name filter decisions, including matched keyword.
- Route override/cache decisions and final fallback to direct.
- Protocol engine start/dial success/failure with duration.
- Unsupported protocol/variant errors explicitly; never silently direct-dial.

---

## What NOT to Log

Never log raw secrets:

- Full subscription URLs/tokens
- UUIDs/passwords/private keys/passphrases
- Proxy auth credentials
- Raw subscription bodies or committed fixtures derived from a live subscription

Use `logger.Redact`, `logger.ShortHash`, and `logger.SafeNodeName` for user
provided values. It is acceptable to log host names, ports, protocols, transport
names, filtered node names, and redacted URL hashes because those are needed for
support diagnostics.

---

## Wrong vs Correct

### Wrong: fake success or fake direct dial

```go
// Wrong: this hides unsupported protocol behavior and bypasses routing intent.
return net.DialTimeout(network, addr, 10*time.Second)
```

### Correct: explicit unsupported error with logs

```go
logger.Proxy().Printf("[protocol] unsupported protocol=%s reason=%s", protocol, reason)
return nil, fmt.Errorf("protocol %s unsupported: %s", protocol, reason)
```

### Wrong: raw subscription URL

```go
logger.Subscription().Printf("import url=%s", rawURL)
```

### Correct: redacted URL/correlation ID

```go
logger.Subscription().Printf("[subscription] import id=%s url=%s", id, logger.Redact(rawURL))
```

## Proxy lifecycle and status contracts

### 1. Scope / Trigger
- Trigger: Smart proxy status and shutdown behavior affects API/UI truthfulness and curl-through-proxy availability.
- Any change touching `internal/proxy`, `internal/manager`, `internal/api/handler_smart.go`, or `main.go` must preserve these contracts.

### 2. Signatures
- `ProxyManager.Status("_smart_") models.ProxyStatus` is the source of truth for runtime smart-proxy state.
- `GET /api/smart/status` returns both runtime and persisted config state:
  - `enabled`: boolean runtime truth (`Status("_smart_").Running`)
  - `running`: same runtime truth, explicit for UI/debugging
  - `configuredEnabled`: persisted auto-start preference from config
  - `port`, `type`, `lanAccess`: configured listener values
- `Server.Stop()` must return after closing the listener and active connections; it must not wait forever for browser/video tunnels.

### 3. Contracts
- The UI/API must not report the smart proxy as enabled solely because `cfg.SmartProxy.Enabled` is true. A process can be half-shutdown or the SOCKS listener can fail while config still says enabled.
- Process shutdown order is: stop HTTP API first, then stop proxy manager. This prevents start/status requests from being accepted while the manager is shutting down and holding lifecycle locks.
- Relay code must close both sides when either direction finishes so long-lived streams cannot keep `Server.Stop()` blocked.
- Route overrides in `~/.pp-proxy/routes.json` must be loaded into each new `SmartRouter`, and override selections should log `route=override`.

### 4. Validation & Error Matrix
- `cfg.SmartProxy.Enabled=true` but `_smart_` not running -> `/api/smart/status.enabled=false`, `configuredEnabled=true`.
- SOCKS listener absent on configured port -> curl through `socks5h://127.0.0.1:<port>` must fail; do not claim success based on config or dial-only logs.
- Active SOCKS tunnel during shutdown -> listener closes, active conns are closed, `Server.Stop()` returns within its bounded wait.
- Route override node unavailable -> log `[router] failed ... route=override error=...` and continue normal route selection.

### 5. Good/Base/Bad Cases
- Good: `ss -ltnp` shows `127.0.0.1:1080`, `/api/smart/status.running=true`, and `curl -x socks5h://127.0.0.1:1080 https://www.google.com/generate_204` returns HTTP 204.
- Base: Smart proxy disabled in config and not running -> `enabled=false`, `configuredEnabled=false`.
- Bad: `/api/smart/status.enabled=true` while `ss` shows no listener on 1080; this is a stale-config bug.

### 6. Tests Required
- Unit test: a connected but idle client must not make `Server.Stop()` block indefinitely.
- Unit test: relay must return when one side closes and must close its peer.
- Live smoke when changing routing/protocol execution: validate with `curl -x socks5h://127.0.0.1:1080`, not only `dial_ok` logs.

### 7. Wrong vs Correct

#### Wrong
```go
// Wrong: reports persisted intent, not actual listener/runtime state.
c.JSON(http.StatusOK, gin.H{"enabled": cfg.SmartProxy.Enabled})
```

#### Correct
```go
status := h.Manager.Status("_smart_")
c.JSON(http.StatusOK, gin.H{
    "enabled": status.Running,
    "running": status.Running,
    "configuredEnabled": cfg.SmartProxy.Enabled,
})
```
