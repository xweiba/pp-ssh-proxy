# Implementation plan

## Phase 0: pre-development checks

- Load Trellis specs with `trellis-before-dev` before editing implementation files.
- Confirm Go toolchain availability. If unavailable, document backend validation limitation.
- Keep this as an inline implementation; no sub-agent dispatch.

## Phase 1: subscription observability and correctness

1. Add persistent file logging helper.
   - Create log directory under app config dir.
   - Log file path should be visible in startup logs and/or import API response.
2. Instrument subscription import/refresh.
   - Add import correlation ID.
   - Log fetch, parse, filter, save nodes, save subscription, config save, response.
3. Fix subscription save error handling.
   - If subscription record save fails after node processing, log and return clear error.
4. Remove pre-import subscription name field in frontend.
   - Backend derives subscription name.
5. Add post-import rename/edit support for subscription names.
6. Add import response counts and UI display.
   - total parsed, created/imported, updated, filtered, log path.

## Phase 2: name-based node filter

1. Add config model for subscription filter keywords.
2. Add API/UI to view/edit keywords if within scope; otherwise hard-code config-file-backed field and document.
3. Apply filter on import and refresh before saving nodes.
4. Add unit tests for case-insensitive contains and blank-line handling.

## Phase 3: app-owned routing cleanup

1. Audit SmartRouter direct-first behavior and align with desired app-owned routing semantics.
2. Remove the current opaque all-nodes `singbox` pool from default SmartRouter node list.
3. Keep SSH/SSH-chain native support.
4. Replace fake dialers with either real engine-backed dialers or explicit unsupported errors.
5. Fix `vmess` mapping; never map VMess to Trojan.

## Phase 4: internal protocol engine

1. Add internal `OutboundEngine` abstraction.
2. Implement best default engine path: SSH/SSH-chain remain native; every non-SSH protocol is executed by embedded sing-box/core per selected node if feasible.
3. Do not implement external sing-box fallback. If embedded core cannot support a node/variant yet, return explicit not-implemented/unsupported error with logs.
4. Ensure each imported non-SSH node creates a true embedded per-node dialer or explicit unsupported error.
5. Add protocol mapping tests from `models.Server` to embedded engine config.

## Phase 5: protocol model/parser preservation

1. Extend `models.Server` for missing transport/security fields needed by SS/Trojan/VMess/VLESS/Hysteria2.
2. Update subscription parser to preserve fields.
3. Update frontend node display/editor if required so saved configs do not drop fields.
4. Add fixtures for representative share links and Clash YAML entries.

## Phase 6: validation

Use the approved live subscription `https://blogzone.me/link/EJ4tfIn4DDVuAV2B?clash=1` for parser/log/filter smoke validation. Do not commit raw subscription content. Expected observed distribution on 2026-07-12: 158 nodes (`vless` 109, `trojan` 32, `hysteria2` 5, `anytls` 12).

1. Run frontend build/lint.
2. Run Go format/tests/build if Go is available.
3. Run parser/filter unit tests.
4. Run smoke test with at least one real node per target protocol when test credentials/subscriptions are available.
5. Verify logs show import details and unsupported/engine errors are actionable.

## Rollback points

- Logging/filtering changes should be independently mergeable from protocol engine changes.
- If embedded engine integration is blocked, do not restore external sing-box fallback. Surface explicit unsupported/not-implemented errors and keep the app-owned routing boundary.
