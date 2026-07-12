export interface Server {
  id: string;
  name: string;
  protocol: string;
  host: string;
  port: number;
  user?: string;
  authMethod?: string;
  password?: string;
  keyPath?: string;
  keyContent?: string;
  passphrase?: string;
  method?: string;
  flow?: string;
  security?: string;
  fingerprint?: string;
  alpn?: string[];
  network?: string;
  path?: string;
  hostHeader?: string;
  serviceName?: string;
  mode?: string;
  obfs?: string;
  obfsPassword?: string;
  upMbps?: number;
  downMbps?: number;
  realityPubKey?: string;
  realityShortId?: string;
  tls?: boolean;
  skipCertVerify?: boolean;
  subscriptionId?: string;
  chainNodes?: string[];
  stale?: boolean;
  createdAt: string;
  updatedAt: string;
}

export interface Subscription {
  id: string;
  name: string;
  url: string;
  refreshInterval: number;
  lastFetched: string;
  enabled: boolean;
  nodeCount: number;
  createdAt: string;
}

export interface Hop {
  serverId: string;
}

export type ProxyType = "socks5" | "socks4" | "http";
export type Page =
  | "overview"
  | "nodes"
  | "subscriptions"
  | "connections"
  | "rules"
  | "logs"
  | "settings";
export type SubPage = "server-editor" | "proxy-editor";

export interface ProxyConfig {
  id: string;
  name: string;
  type: ProxyType;
  localPort: number;
  hops: Hop[];
  authUser?: string;
  authPass?: string;
  lanAccess: boolean;
  enabled: boolean;
  createdAt: string;
  updatedAt: string;
}

export interface ProxyStatus {
  proxyId: string;
  running: boolean;
  type: ProxyType;
  localPort: number;
  connectedAt?: string;
  bytesIn: number;
  bytesOut: number;
  activeConns: number;
  error?: string;
}

export interface SubscriptionConfig {
  excludeNameKeywords: string[];
  excludeNameExpression?: string;
}

export interface SubscriptionImportResult {
  ok: boolean;
  total: number;
  parsed?: number;
  imported: number;
  updated: number;
  skipped?: number;
  filtered?: number;
  subId?: string;
  subName?: string;
  logPath?: string;
  protocols?: Record<string, number>;
}

export interface PathResult {
  path: string;
  candidateSource?: string;
  nodeId?: string;
  nodeName?: string;
  protocol?: string;
  status: string;
  latency: number;
  error?: string;
}
export interface DecisionStep {
  at: string;
  stage: string;
  message: string;
  nodeId?: string;
  nodeName?: string;
  path?: string;
  status?: string;
  error?: string;
}
export interface SkippedNode {
  nodeId: string;
  nodeName: string;
  protocol: string;
  reason: string;
  cooldownUntil?: string;
  lastError?: string;
}
export interface ProbeNodeResult {
  nodeId: string;
  nodeName: string;
  protocol: string;
  status: string;
  latency?: number;
  speedMbps?: number;
  downloadBytes?: number;
  error?: string;
  startedAt?: string;
  finishedAt?: string;
}
export interface ProbeTrace {
  batchId: string;
  status: string;
  nodeCount: number;
  completedCount: number;
  failedCount?: number;
  lastError?: string;
  bestNode?: string;
  bestName?: string;
  bestLatency?: number;
  bestSpeedMbps?: number;
  nodes?: ProbeNodeResult[];
  startedAt: string;
  updatedAt: string;
}
export interface NodeHealthSnapshot {
  domainKey: string;
  nodeId: string;
  nodeName: string;
  protocol: string;
  status: string;
  cooldownUntil?: string;
  lastError?: string;
  failCount: number;
  lastLatencyMs: number;
  lastSpeedMbps?: number;
  lastSuccessAt?: string;
  lastFailureAt?: string;
}
export interface DecisionTrace {
  sessionId: string;
  target: string;
  domain: string;
  domainKey: string;
  startedAt: string;
  updatedAt: string;
  finishedAt?: string;
  decisionMode: string;
  finalPath: string;
  selectedNode: string;
  selectedName: string;
  selectedReason: string;
  dataStatus?: string;
  httpStatus?: number;
  bytesIn?: number;
  bytesOut?: number;
  sessionDuration?: number;
  directResult?: PathResult;
  proxyResult?: PathResult;
  backgroundProbe?: ProbeTrace;
  decisionSteps: DecisionStep[];
  skippedNodes: SkippedNode[];
  domainPolicy: NodeHealthSnapshot[];
}
export interface RouteAttempt {
  node: string;
  nodeName: string;
  latency: number;
  success: boolean;
  timestamp: string;
}
export interface ConnectionRecord {
  id: string;
  target: string;
  domain: string;
  domainKey?: string;
  timestamp: string;
  currentNode: string;
  currentNodeName: string;
  latency: number;
  duration: number;
  bytesIn: number;
  bytesOut: number;
  speedIn: number;
  speedOut: number;
  avgSpeedIn: number;
  avgSpeedOut: number;
  httpStatus?: number;
  dataStatus: string;
  success: boolean;
  status: string;
  smartRouting: boolean;
  nextBestNode?: string;
  nextBestNodeName?: string;
  nextBestLatency?: number;
  nextBestSpeed?: number;
  routeHistory: RouteAttempt[];
  routeTrace?: DecisionTrace;
}
export interface TrafficSample {
  timestamp: string;
  bytesIn: number;
  bytesOut: number;
  speedIn: number;
  speedOut: number;
  activeConns: number;
}
export interface RouteRuleGroup {
  id: string;
  name: string;
  enabled: boolean;
  expression: string;
  nodeExpression?: string;
  mode: "include" | "exclude";
  nodeIds: string[];
  priority: number;
  createdAt: string;
  updatedAt: string;
}
export interface SpeedTestResult {
  id: string;
  name: string;
  protocol: string;
  reachable: boolean;
  latency: number;
  error?: string;
}
export interface LogFileInfo {
  name: string;
  size: number;
  updatedAt: string;
}
export interface LogPayload {
  name: string;
  lines: string[];
}
