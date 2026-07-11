export interface Server {
  id: string
  name: string
  host: string
  port: number
  user: string
  authMethod: 'password' | 'key' | 'agent'
  password?: string
  keyPath?: string
  keyContent?: string
  passphrase?: string
  strictHostKey: boolean
  createdAt: string
  updatedAt: string
}

export interface Hop {
  serverId: string
}

export type ProxyType = 'socks5' | 'socks4' | 'http'

export interface ProxyConfig {
  id: string
  name: string
  type: ProxyType
  localPort: number
  hops: Hop[]
  authUser?: string
  authPass?: string
  lanAccess: boolean
  enabled: boolean
  createdAt: string
  updatedAt: string
}

export interface ProxyStatus {
  proxyId: string
  running: boolean
  type: ProxyType
  localPort: number
  connectedAt?: string
  bytesIn: number
  bytesOut: number
  activeConns: number
  error?: string
}

export type Page = 'dashboard' | 'servers' | 'server-editor' | 'proxy-editor' | 'settings'
