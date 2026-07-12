# Subscription Guidelines

## Scenario: Node-name filter expression contract

### 1. Scope / Trigger
- Trigger: subscription import/refresh filters nodes before they are written into the app config, and the filter is configured from the frontend through `/api/subscription/config`.
- This is a cross-layer contract: backend model, config persistence, import/refresh filtering, frontend modal, and tests must agree on the same expression field.

### 2. Signatures
- Backend config model:
  ```go
  type SubscriptionConfig struct {
      ExcludeNameKeywords   []string `json:"excludeNameKeywords"`   // legacy fallback
      ExcludeNameExpression string   `json:"excludeNameExpression"` // preferred
  }
  ```
- API:
  - `GET /api/subscription/config -> SubscriptionConfig`
  - `PUT /api/subscription/config <- SubscriptionConfig -> SubscriptionConfig`
- Filtering entry point:
  ```go
  subscription.FilterServersByNameConfig(servers []*models.Server, cfg models.SubscriptionConfig) (subscription.FilterResult, error)
  ```

### 3. Contracts
- `excludeNameExpression` is the preferred filter language.
- The expression language is the same non-regex route-rule parser: keyword tokens, `()`, `||`, and `&&`.
- Expressions are matched case-insensitively against node names.
- If `excludeNameExpression` is blank, backend falls back to legacy `excludeNameKeywords` substring matching.
- Filtered nodes are excluded from import/refresh and logged with the matched expression/keyword.

### 4. Validation & Error Matrix
- Empty expression -> valid; no expression filtering.
- Invalid syntax, missing operand, missing parenthesis, or regex/operator characters -> `400` from config save or import/refresh error if an invalid persisted config is encountered.
- Expression filters every parsed node -> import/refresh fails with the existing “all nodes filtered” error.

### 5. Good/Base/Bad Cases
- Good: `(剩余 || 流量 || test) || (将在 && 恢复)` filters metadata/unavailable/test nodes.
- Base: blank expression keeps all parsed nodes.
- Bad: `test &&` is rejected by the parser instead of being silently treated as a literal string.

### 6. Tests Required
- Unit test expression filtering keeps and filters the expected node names.
- Unit test invalid expressions return an error.
- Existing legacy keyword tests must keep passing.
- Frontend build must verify `SubscriptionConfig.excludeNameExpression` stays typed.

### 7. Wrong vs Correct

#### Wrong
```go
// Treating the whole expression as one substring silently breaks || / && / ().
FilterServersByName(servers, []string{"test || 剩余"})
```

#### Correct
```go
result, err := subscription.FilterServersByNameConfig(servers, cfg.Subscription)
if err != nil { /* return a visible config/import error */ }
```
