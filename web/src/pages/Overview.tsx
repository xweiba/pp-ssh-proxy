import { useState, useEffect } from 'react'
import { Page, TrafficSample } from '../types'
import { useServers } from '../hooks/useServers'
import { useWebSocket } from '../hooks/useWebSocket'
import { getToken, runtimeApi } from '../api/client'

interface Props { onNavigate: (page: Page, editId?: string, subPage?: string) => void }

type HoverPoint = { index: number; x: number } | null

export default function Overview({ onNavigate }: Props) {
  const { servers } = useServers()
  const { statuses } = useWebSocket()
  const [update, setUpdate] = useState<{hasUpdate:boolean,latest:string,url:string}|null>(null)
  const [smart, setSmart] = useState({ enabled: false, port: 1080, lanAccess: false })
  const [sysProxy, setSysProxy] = useState(false)
  const [sysLoading, setSysLoading] = useState(true)
  const [toggling, setToggling] = useState<'smart'|'sys'|null>(null)
  const [traffic, setTraffic] = useState<TrafficSample[]>([])
  const [hover, setHover] = useState<HoverPoint>(null)

  useEffect(() => {
    fetch('/api/version/latest').then(r=>r.json()).then(d=>{if(d.hasUpdate)setUpdate(d)}).catch(()=>{})
    fetch('/api/smart/status').then(r => r.json()).then(setSmart).catch(() => {})
    fetch('/api/sysproxy/status').then(r => r.json()).then(d => setSysProxy(d.enabled)).finally(() => setSysLoading(false)).catch(() => setSysLoading(false))
    runtimeApi.trafficSamples().then(setTraffic).catch(() => {})
    const trafficTimer = setInterval(() => runtimeApi.trafficSamples().then(setTraffic).catch(() => {}), 2000)
    return () => clearInterval(trafficTimer)
  }, [])

  const runningProxies = statuses.filter(s => s.running)
  const totalIn = runningProxies.reduce((s, x) => s + x.bytesIn, 0)
  const totalOut = runningProxies.reduce((s, x) => s + x.bytesOut, 0)
  const activeConns = runningProxies.reduce((s, x) => s + x.activeConns, 0)

  const sshServers = servers.filter(s => s.protocol === 'ssh' || s.protocol === 'ssh-chain')
  const proxyServers = servers.filter(s => s.protocol !== 'ssh' && s.protocol !== 'ssh-chain')

  const toggleSmart = async () => {
    setToggling('smart')
    const token = getToken()
    try {
      const ep = smart.enabled ? '/api/smart/stop' : '/api/smart/start'
      await fetch(ep, { method: 'POST', headers: { Authorization: `Bearer ${token}` } })
      setSmart({ ...smart, enabled: !smart.enabled })
    } catch {} finally { setToggling(null) }
  }

  const toggleSys = async () => {
    setToggling('sys')
    try {
      const token = getToken()
      await fetch('/api/sysproxy/toggle', {
        method: 'POST', headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${token}` },
        body: JSON.stringify({ enabled: !sysProxy, port: smart.port || 1080, type: 'socks5' }),
      })
      setSysProxy(!sysProxy)
    } catch {} finally { setToggling(null) }
  }

  const fmtBytes = (b: number) => b < 1024 ? b + 'B' : b < 1048576 ? (b/1024).toFixed(1)+'KB' : b < 1073741824 ? (b/1048576).toFixed(1)+'MB' : (b/1073741824).toFixed(1)+'GB'
  const fmtSpeed = (m: number) => m < 1 ? (m*1000).toFixed(1)+'Kbps' : m < 1000 ? m.toFixed(1)+'Mbps' : (m/1000).toFixed(2)+'Gbps'
  const chart = traffic.slice(-60)
  const maxSpeed = Math.max(1, ...chart.map(x => Math.max(x.speedIn || 0, x.speedOut || 0)))
  const yTicks = [1, 0.75, 0.5, 0.25, 0].map(r => ({ y: 4 + (1-r)*92, label: fmtSpeed(maxSpeed * r) }))
  const point = (p: TrafficSample, i: number, kind: 'speedIn'|'speedOut') => {
    const x = chart.length === 1 ? 0 : (i / (chart.length - 1)) * 100
    const y = 100 - Math.min(100, ((p[kind] || 0) / maxSpeed) * 92 + 4)
    return { x, y }
  }
  const linePath = (kind: 'speedIn'|'speedOut') => {
    if (chart.length === 0) return ''
    return chart.map((p, i) => {
      const pt = point(p, i, kind)
      return `${i === 0 ? 'M' : 'L'} ${pt.x.toFixed(2)} ${pt.y.toFixed(2)}`
    }).join(' ')
  }
  const hoverSample = hover && chart[hover.index]

  return (
    <div className="animate-slide-up space-y-6">
      <div className="relative overflow-hidden rounded-3xl border border-white/5 bg-gradient-to-br from-blue-500/15 via-slate-900/70 to-cyan-500/10 p-6 shadow-2xl shadow-blue-950/20">
        <div className="absolute -right-16 -top-16 h-44 w-44 rounded-full bg-blue-500/20 blur-3xl" />
        <div className="absolute right-24 top-10 h-28 w-28 rounded-full bg-cyan-400/10 blur-2xl" />
        <div className="relative"><div className="inline-flex items-center gap-2 rounded-full border border-cyan-400/20 bg-cyan-500/10 px-3 py-1 text-[11px] text-cyan-200 mb-3">Smart Routing Console</div><h2 className="text-3xl font-bold text-white tracking-tight">总览</h2><p className="text-slate-400 text-sm mt-1">默认直连优先 · 代理保留域名到节点解析 · 实时上下行可观测</p></div>
      </div>
      {update && (
        <div className="bg-blue-500/10 border border-blue-500/20 rounded-xl p-3 flex items-center justify-between">
          <span className="text-sm text-blue-400">新版本 v{update.latest} 可用</span>
          <a href={update.url} target="_blank" className="px-3 py-1 bg-blue-500 text-white rounded-lg text-xs">下载</a>
        </div>
      )}

      <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-4 gap-4">
        <div className={`rounded-3xl p-5 border transition-all glass-card ${sysProxy ? 'bg-emerald-500/5 border-emerald-500/30' : 'bg-slate-900 border-slate-800'}`}>
          <div className="flex items-center justify-between gap-3">
            <div className="flex items-center gap-4 min-w-0">
              <div className={`w-10 h-10 rounded-xl flex items-center justify-center text-lg ${sysProxy ? 'bg-emerald-500/20 text-emerald-400' : 'bg-slate-800 text-slate-500'}`}>🌐</div>
              <div className="min-w-0"><h3 className="text-base font-bold text-white">系统代理</h3><p className={`text-xs mt-0.5 ${sysProxy ? 'text-emerald-400' : 'text-slate-500'}`}>{sysLoading ? '检查中...' : sysProxy ? 'SOCKS5 127.0.0.1:'+(smart.port||1080) : '未开启'}</p></div>
            </div>
            <button onClick={toggleSys} disabled={toggling==='sys' || sysLoading} className={`relative inline-flex h-8 w-14 items-center rounded-full transition-all shrink-0 ${sysProxy ? 'bg-emerald-500' : 'bg-slate-700'} ${toggling==='sys' ? 'opacity-50' : ''}`}><span className={`inline-block h-6 w-6 rounded-full bg-white shadow-sm transition-transform ${sysProxy ? 'translate-x-7' : 'translate-x-1'}`} /></button>
          </div>
        </div>

        <div className={`rounded-3xl p-5 border transition-all glass-card ${smart.enabled ? 'bg-blue-500/5 border-blue-500/20' : 'bg-slate-900 border-slate-800'}`}>
          <div className="flex items-center justify-between gap-3">
            <div className="flex items-center gap-4 min-w-0">
              <div className={`w-10 h-10 rounded-xl flex items-center justify-center text-lg ${smart.enabled ? 'bg-blue-500/20 text-blue-400' : 'bg-slate-800 text-slate-500'}`}>🧠</div>
              <div className="min-w-0"><h3 className="text-base font-bold text-white">智能代理</h3><p className="text-xs text-slate-500 mt-0.5">{smart.enabled ? <>端口 <code className="text-blue-400">{smart.port}</code> · {activeConns} 连接</> : '已停止'}</p></div>
            </div>
            <button onClick={toggleSmart} disabled={toggling==='smart'} className={`relative inline-flex h-8 w-14 items-center rounded-full transition-all shrink-0 ${smart.enabled ? 'bg-blue-500' : 'bg-slate-700'} ${toggling==='smart' ? 'opacity-50' : ''}`}><span className={`inline-block h-6 w-6 rounded-full bg-white shadow-sm transition-transform ${smart.enabled ? 'translate-x-7' : 'translate-x-1'}`} /></button>
          </div>
        </div>

        <div onClick={() => onNavigate('nodes')} className="glass-card rounded-3xl p-5 hover:border-blue-400/30 cursor-pointer transition-colors">
          <div className="flex items-center justify-between mb-2"><h3 className="text-sm font-semibold text-white">SSH 节点</h3><span className="text-3xl font-bold text-white">{sshServers.length}</span></div>
          <p className="text-xs text-slate-500">SSH / SSH chain 原生执行</p>
        </div>
        <div onClick={() => onNavigate('nodes')} className="glass-card rounded-3xl p-5 hover:border-blue-400/30 cursor-pointer transition-colors">
          <div className="flex items-center justify-between mb-2"><h3 className="text-sm font-semibold text-white">代理节点</h3><span className="text-3xl font-bold text-white">{proxyServers.length}</span></div>
          <p className="text-xs text-slate-500">SS / VMess / Trojan / VLESS / Hysteria2</p>
        </div>
      </div>

      <div className="grid grid-cols-1 xl:grid-cols-[360px,1fr] gap-4">
        <div className="glass-card rounded-3xl p-5">
          <div className="flex items-center justify-between mb-4"><div><h3 className="text-sm font-semibold text-white">浏览状态</h3><p className="text-xs text-slate-500 mt-0.5">放在总览下方，避免挤占顶部状态块。</p></div><span className={`text-[11px] px-2 py-1 rounded-lg ${smart.enabled ? 'bg-emerald-500/10 text-emerald-300' : 'bg-slate-800 text-slate-400'}`}>{smart.enabled ? 'ready' : 'stopped'}</span></div>
          <div className="grid grid-cols-2 gap-3">
            {[{l:'累计下载',v:fmtBytes(totalIn),c:'text-blue-400'},{l:'真实上传',v:fmtBytes(totalOut),c:'text-emerald-400'},{l:'活跃连接',v:activeConns,c:'text-white'},{l:'节点池',v:servers.length,c:'text-white'}].map(s => <div key={s.l} className="rounded-2xl bg-slate-950/40 border border-slate-800 p-3"><div className={`text-lg font-bold font-mono ${s.c}`}>{s.v}</div><div className="text-[10px] text-slate-500 mt-1">{s.l}</div></div>)}
          </div>
        </div>

        <div className="glass-card rounded-3xl p-5">
          <div className="flex items-center justify-between mb-3">
            <div><h3 className="text-sm font-semibold text-white">实时流量趋势</h3><p className="text-xs text-slate-500 mt-0.5">下载 / 真实上传速度，Y 轴展示速度基准，悬浮查看采样值。</p></div>
            <div className="text-xs text-slate-500">峰值 {fmtSpeed(maxSpeed)}</div>
          </div>
          <div className="relative h-56 rounded-2xl border border-white/5 bg-slate-950/30 p-3 pl-16 shadow-inner shadow-black/20 overflow-hidden">
            <div className="absolute left-3 top-3 bottom-3 w-12 pointer-events-none">
              {yTicks.map(t => <div key={t.label + t.y} className="absolute right-0 -translate-y-1/2 text-[10px] text-slate-500 font-mono" style={{ top: `${t.y}%` }}>{t.label}</div>)}
            </div>
            {chart.length === 0 ? <div className="absolute inset-0 flex items-center justify-center text-xs text-slate-600">暂无流量样本</div> : (
              <div className="relative h-full" onMouseMove={e => {
                const rect = e.currentTarget.getBoundingClientRect()
                const ratio = Math.min(1, Math.max(0, (e.clientX - rect.left) / rect.width))
                const index = Math.round(ratio * (chart.length - 1))
                setHover({ index, x: ratio * 100 })
              }} onMouseLeave={() => setHover(null)}>
                <svg viewBox="0 0 100 100" preserveAspectRatio="none" className="w-full h-full">
                  <defs>
                    <linearGradient id="downFillOverview" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stopColor="rgb(96 165 250)" stopOpacity="0.25"/><stop offset="100%" stopColor="rgb(96 165 250)" stopOpacity="0"/></linearGradient>
                    <linearGradient id="upFillOverview" x1="0" y1="0" x2="0" y2="1"><stop offset="0%" stopColor="rgb(52 211 153)" stopOpacity="0.22"/><stop offset="100%" stopColor="rgb(52 211 153)" stopOpacity="0"/></linearGradient>
                  </defs>
                  {yTicks.map(t => <line key={t.y} x1="0" x2="100" y1={t.y} y2={t.y} stroke="rgba(148,163,184,.12)" strokeWidth="0.3" />)}
                  <path d={`${linePath('speedIn')} L 100 100 L 0 100 Z`} fill="url(#downFillOverview)" />
                  <path d={`${linePath('speedOut')} L 100 100 L 0 100 Z`} fill="url(#upFillOverview)" />
                  <path d={linePath('speedIn')} fill="none" stroke="rgb(96 165 250)" strokeWidth="1.8" vectorEffect="non-scaling-stroke" strokeLinecap="round" strokeLinejoin="round" />
                  <path d={linePath('speedOut')} fill="none" stroke="rgb(52 211 153)" strokeWidth="1.8" vectorEffect="non-scaling-stroke" strokeLinecap="round" strokeLinejoin="round" />
                  {hoverSample && <line x1={hover!.x} x2={hover!.x} y1="0" y2="100" stroke="rgba(226,232,240,.45)" strokeWidth="0.5" vectorEffect="non-scaling-stroke" strokeDasharray="3 3" />}
                </svg>
                {hoverSample && <div className="absolute top-3 z-10 rounded-xl border border-slate-700 bg-slate-950/95 px-3 py-2 text-[11px] shadow-xl pointer-events-none" style={{ left: `${Math.min(78, Math.max(0, hover!.x))}%` }}>
                  <div className="font-mono text-slate-300">{new Date(hoverSample.timestamp).toLocaleTimeString()}</div>
                  <div className="mt-1 text-blue-400">下载 {fmtSpeed(hoverSample.speedIn || 0)}</div>
                  <div className="text-emerald-400">上传 {fmtSpeed(hoverSample.speedOut || 0)}</div>
                  <div className="text-slate-500">连接 {hoverSample.activeConns || 0}</div>
                </div>}
              </div>
            )}
          </div>
          <div className="flex flex-wrap gap-4 mt-2 text-[11px] text-slate-500"><span className="text-blue-400">■ 下载</span><span className="text-emerald-400">■ 真实上传</span><span>活跃连接 {activeConns}</span></div>
        </div>
      </div>
    </div>
  )
}
