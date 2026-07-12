import { Server, ProxyConfig, ProxyStatus, SubscriptionConfig, SubscriptionImportResult, Subscription, TrafficSample, DecisionTrace, NodeHealthSnapshot, ConnectionRecord, RouteRuleGroup, SpeedTestResult, LogFileInfo, LogPayload } from '../types'

const BASE = '/api'

const TOKEN_KEY = 'ssh_proxy_token'

export function getToken(): string | null {
  return localStorage.getItem(TOKEN_KEY)
}

export function setToken(token: string) {
  localStorage.setItem(TOKEN_KEY, token)
}

export function clearToken() {
  localStorage.removeItem(TOKEN_KEY)
}

function authHeaders(): Record<string, string> {
  const token = getToken()
  const headers: Record<string, string> = { 'Content-Type': 'application/json' }
  if (token) headers['Authorization'] = `Bearer ${token}`
  return headers
}

async function request<T>(url: string, options?: RequestInit & { timeoutMs?: number }): Promise<T> {
  const controller = new AbortController()
  const timeoutMs = options?.timeoutMs ?? 30000
  const { timeoutMs: _timeoutMs, ...fetchOptions } = options ?? {}
  const timeout = setTimeout(() => controller.abort(), timeoutMs)
  let res: Response
  try {
    res = await fetch(`${BASE}${url}`, { headers: authHeaders(), signal: controller.signal, ...fetchOptions })
  } catch (err) {
    if (err instanceof DOMException && err.name === 'AbortError') {
      throw new Error(`请求超时（${Math.round(timeoutMs / 1000)}秒）。请查看后端日志确认导入进度。`)
    }
    throw err
  } finally {
    clearTimeout(timeout)
  }
  if (res.status === 401) {
    clearToken()
    window.location.reload()
    throw new Error('Unauthorized')
  }
  if (!res.ok) {
    const err = await res.json().catch(() => ({ error: res.statusText }))
    throw new Error(err.error || res.statusText)
  }
  return res.json()
}

// --- Auth ---

export const authApi = {
  login: (password: string) =>
    request<{ token: string }>('/auth/login', { method: 'POST', body: JSON.stringify({ password }) }),
  check: () => request<{ ok: boolean }>('/auth/check'),
  changePassword: (oldPassword: string, newPassword: string) =>
    request<{ ok: boolean; message: string }>('/auth/change-password', {
      method: 'POST',
      body: JSON.stringify({ oldPassword, newPassword }),
    }),
}

// --- System ---

export const systemApi = {
  getAutoStart: () => request<{ enabled: boolean; platform: string }>('/system/autostart'),
  setAutoStart: (enabled: boolean) =>
    request<{ enabled: boolean }>('/system/autostart', { method: 'POST', body: JSON.stringify({ enabled }) }),
  restart: () => request<{ ok: boolean }>('/system/restart', { method: 'POST' }),
  setPort: (port: number) =>
    request<{ ok: boolean; message: string }>('/system/port', { method: 'POST', body: JSON.stringify({ port }) }),
  getVersion: () =>
    request<{ version: string; name: string; serviceId: string; webPort: number }>('/version'),
  checkUpdate: () =>
    request<{ current: string; latest: string; hasUpdate: boolean; url: string }>('/version/latest'),
  exportConfig: async (password?: string) => {
    const token = getToken()
    const params = password ? `?password=${encodeURIComponent(password)}` : ''
    const res = await fetch(`/api/system/export${params}`, {
      headers: token ? { Authorization: `Bearer ${token}` } : {},
    })
    if (!res.ok) throw new Error('导出失败')
    const blob = await res.blob()
    const filename = password ? 'ssh-proxy-backup.enc' : 'ssh-proxy-backup.json'
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url; a.download = filename; a.click()
    URL.revokeObjectURL(url)
  },
  importSubscription: (url: string, raw: string) =>
    request<{ ok: boolean; total: number; imported: number; skipped: number }>('/subscription/import', {
      method: 'POST',
      body: JSON.stringify({ url, raw }),
    }),
  importConfig: async (file: File, password?: string) => {
    const token = getToken()
    const params = password ? `?password=${encodeURIComponent(password)}` : ''
    const res = await fetch(`/api/system/import${params}`, {
      method: 'POST',
      headers: token ? { Authorization: `Bearer ${token}` } : {},
      body: file,
    })
    if (!res.ok) {
      const err = await res.json().catch(() => ({ error: '导入失败' }))
      throw new Error(err.error || '导入失败')
    }
    return res.json() as Promise<{ ok: boolean; servers: number; proxies: number }>
  },
}


// --- Subscriptions ---

export const subApi = {
  list: () => request<import('../types').Subscription[]>('/subscriptions'),
  importSub: (url: string, raw: string) =>
    request<SubscriptionImportResult>('/subscription/import', {
      method: 'POST',
      body: JSON.stringify({ url, raw }),
      timeoutMs: 120000,
    }),
  updateSub: (id: string, patch: { name?: string; refreshInterval?: number; enabled?: boolean } | string) =>
    request<Subscription>(`/subscriptions/${id}`, { method: 'PUT', body: JSON.stringify(typeof patch === 'string' ? { name: patch } : patch) }),
  getConfig: () => request<SubscriptionConfig>('/subscription/config'),
  updateConfig: (cfg: SubscriptionConfig) =>
    request<SubscriptionConfig>('/subscription/config', { method: 'PUT', body: JSON.stringify(cfg) }),
  deleteSub: (id: string, removeNodes: boolean) =>
    request<{ ok: boolean }>(`/subscriptions/${id}`, { method: 'DELETE', body: JSON.stringify({ removeNodes }) }),
  refreshSub: (id: string) =>
    request<SubscriptionImportResult>(`/subscriptions/${id}/refresh`, { method: 'POST', timeoutMs: 120000 }),
}


// --- Servers ---

export const serversApi = {
  list: () => request<Server[]>('/servers'),
  get: (id: string) => request<Server>(`/servers/${id}`),
  create: (s: Omit<Server, 'id' | 'createdAt' | 'updatedAt'>) =>
    request<Server>('/servers', { method: 'POST', body: JSON.stringify(s) }),
  update: (id: string, s: Partial<Server>) =>
    request<Server>(`/servers/${id}`, { method: 'PUT', body: JSON.stringify(s) }),
  delete: (id: string) => request<{ ok: boolean }>(`/servers/${id}`, { method: 'DELETE' }),
  test: (id: string) => request<{ success: boolean; error?: string }>(`/servers/${id}/test`, { method: 'POST' }),
  rename: (id: string, name: string) => request<Server>(`/servers/${id}/name`, { method: 'PATCH', body: JSON.stringify({ name }) }),
}

// --- Proxies ---

export const proxiesApi = {
  list: () => request<ProxyConfig[]>('/proxies'),
  get: (id: string) => request<{ config: ProxyConfig; status: ProxyStatus }>(`/proxies/${id}`),
  create: (p: Omit<ProxyConfig, 'id' | 'createdAt' | 'updatedAt'>) =>
    request<{ config: ProxyConfig; status: ProxyStatus }>('/proxies', { method: 'POST', body: JSON.stringify(p) }),
  update: (id: string, p: Partial<ProxyConfig>) =>
    request<{ config: ProxyConfig; status: ProxyStatus }>(`/proxies/${id}`, { method: 'PUT', body: JSON.stringify(p) }),
  delete: (id: string) => request<{ ok: boolean }>(`/proxies/${id}`, { method: 'DELETE' }),
  start: (id: string) => request<{ ok: boolean; status: ProxyStatus }>(`/proxies/${id}/start`, { method: 'POST' }),
  stop: (id: string) => request<{ ok: boolean }>(`/proxies/${id}/stop`, { method: 'POST' }),
  status: (id: string) => request<ProxyStatus>(`/proxies/${id}/status`),
}

// --- Runtime diagnostics ---

export const runtimeApi = {
  connections: () => request<ConnectionRecord[]>('/connections'),
  trafficSamples: () => request<TrafficSample[]>('/traffic/samples'),
  routeTraces: () => request<DecisionTrace[]>('/routes/traces'),
  routeTrace: (id: string) => request<DecisionTrace>(`/routes/traces/${id}`),
  routeHealth: (domain?: string) => request<NodeHealthSnapshot[]>(`/routes/health${domain ? `?domain=${encodeURIComponent(domain)}` : ''}`),
  connectionsScoped: (scope: 'active'|'all') => request<ConnectionRecord[]>(`/connections?scope=${scope}`),
}

export const speedApi = {
  one: (id: string) => request<SpeedTestResult>(`/speed/${id}`),
  all: () => request<SpeedTestResult[]>('/speed/all', { method: 'POST', timeoutMs: 120000 }),
}

export const routeRulesApi = {
  list: () => request<RouteRuleGroup[]>('/routes/rules'),
  create: (rule: Partial<RouteRuleGroup>) => request<RouteRuleGroup>('/routes/rules', { method: 'POST', body: JSON.stringify(rule) }),
  update: (id: string, rule: Partial<RouteRuleGroup>) => request<RouteRuleGroup>(`/routes/rules/${id}`, { method: 'PUT', body: JSON.stringify(rule) }),
  delete: (id: string) => request<{ok:boolean}>(`/routes/rules/${id}`, { method: 'DELETE' }),
}

export const logsApi = {
  list: () => request<LogFileInfo[]>('/logs'),
  get: (name: string, tail = 300) => request<LogPayload>(`/logs/${encodeURIComponent(name)}?tail=${tail}`),
}
