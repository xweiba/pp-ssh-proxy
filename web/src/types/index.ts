export interface Server {
  id: string; name: string; protocol: string; host: string; port: number
  user?: string; authMethod?: string; password?: string
  keyPath?: string; keyContent?: string; passphrase?: string
  method?: string; network?: string; path?: string; hostHeader?: string
  tls?: boolean; skipCertVerify?: boolean
  subscriptionId?: string; chainNodes?: string[]; stale?: boolean
  createdAt: string; updatedAt: string
}

export interface Subscription {
  id: string; name: string; url: string
  refreshInterval: number; lastFetched: string
  enabled: boolean; nodeCount: number; createdAt: string
}

export interface Hop { serverId: string }

export type ProxyType = 'socks5' | 'socks4' | 'http'
export type Page = 'overview' | 'nodes' | 'subscriptions' | 'connections' | 'rules' | 'settings'
export type SubPage = 'server-editor' | 'proxy-editor'

export interface ProxyConfig {
  id: string; name: string; type: ProxyType; localPort: number
  hops: Hop[]; authUser?: string; authPass?: string
  lanAccess: boolean; enabled: boolean
  createdAt: string; updatedAt: string
}

export interface ProxyStatus {
  proxyId: string; running: boolean; type: ProxyType; localPort: number
  connectedAt?: string; bytesIn: number; bytesOut: number; activeConns: number
  error?: string
}
