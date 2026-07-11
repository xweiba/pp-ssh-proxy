import { Server, ProxyConfig, ProxyStatus } from '../types'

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

async function request<T>(url: string, options?: RequestInit): Promise<T> {
  const res = await fetch(`${BASE}${url}`, { headers: authHeaders(), ...options })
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
