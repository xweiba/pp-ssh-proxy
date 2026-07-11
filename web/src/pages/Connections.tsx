import { useState, useEffect, useRef } from 'react'

interface RouteAttempt { node:string;nodeName:string;latency:number;success:boolean;timestamp:string }
interface ConnRecord { id:string;domain:string;currentNodeName:string;latency:number;speedIn:number;speedOut:number;status:string;target:string;timestamp:string;routeHistory:RouteAttempt[] }

function fmtDur(d: number) { if(d<1e9)return d>0?Math.round(d/1e6)+'ms':'—'; return (d/1e9).toFixed(1)+'s' }
function fmtSpeed(mbps: number) { return mbps<1?(mbps*1000).toFixed(1)+'Kbps':mbps.toFixed(1)+'Mbps' }
function fmtTime(t: string) { return new Date(t).toLocaleTimeString() }

function AnimatedFlow({ conn, animStep }: { conn: ConnRecord; animStep: number }) {
  const history = conn.routeHistory || []

  // Node positions for the flow chart
  const nodes = [
    { id:'src', x:40, y:50, label:'请求', sub:conn.domain, color:'#6366f1' },
    { id:'cache', x:150, y:30, label:'缓存', sub:'查询中...', color:'#8b5cf6' },
    { id:'direct', x:260, y:50, label:'直连', sub:'尝试中...', color:'#3b82f6' },
    ...history.map((h, i) => ({
      id:`hop${i}`, x:370 + i*130, y: Math.sin(i*1.5)*25 + 50,
      label: h.nodeName.slice(0, 10), sub: h.success?'成功':'失败', color: h.success?'#10b981':'#ef4444'
    })),
    { id:'target', x:370 + history.length*130, y:50, label:'目标', sub:conn.domain, color:'#f59e0b' }
  ]

  const visibleNodes = nodes.filter((_, i) => animStep >= i)
  const visibleEdges = visibleNodes.slice(1).map((n, i) => ({ from: visibleNodes[i], to: n }))

  return (
    <svg viewBox={`0 0 ${Math.max(500, 420 + history.length*130)} 120`} className="w-full" style={{height:'120px'}}>
      {/* Grid background */}
      <defs>
        <pattern id="grid" width="20" height="20" patternUnits="userSpaceOnUse">
          <path d="M 20 0 L 0 0 0 20" fill="none" stroke="#1e293b" strokeWidth="0.5" opacity="0.3"/>
        </pattern>
        <filter id="glow"><feGaussianBlur stdDeviation="2" result="blur"/><feMerge><feMergeNode in="blur"/><feMergeNode in="SourceGraphic"/></feMerge></filter>
        <marker id="arrow" viewBox="0 0 6 6" refX="6" refY="3" markerWidth="6" markerHeight="6" orient="auto">
          <path d="M0,0 L6,3 L0,6" fill="#475569"/>
        </marker>
        <linearGradient id="lineGrad" x1="0%" y1="0%" x2="100%">
          <stop offset="0%" stopColor="#6366f1"/><stop offset="50%" stopColor="#3b82f6"/><stop offset="100%" stopColor="#10b981"/>
        </linearGradient>
      </defs>

      <rect width="100%" height="100%" fill="url(#grid)" rx="8"/>

      {/* Animated edges */}
      {visibleEdges.map(({from, to}, i) => (
        <g key={i} opacity={animStep > i+1 ? 1 : 0.3}>
          <line x1={from.x+15} y1={from.y} x2={to.x-15} y2={to.y}
            stroke={history[i]?.success ? '#10b981' : i===0 ? '#3b82f6' : '#ef4444'}
            strokeWidth="2" markerEnd="url(#arrow)" strokeDasharray={animStep > i+1 ? '0' : '4'}
            opacity={animStep > i+1 ? 1 : 0.5}>
            {animStep === i+1 && (
              <animate attributeName="stroke-dashoffset" from="20" to="0" dur="0.5s" repeatCount="1"/>
            )}
          </line>
          {/* Flowing dot */}
          {animStep > i+1 && (
            <circle r="3" fill={history[i]?.success ? '#10b981' : '#ef4444'} filter="url(#glow)">
              <animateMotion dur="1.5s" repeatCount="indefinite" path={`M${from.x+15},${from.y} L${to.x-15},${to.y}`}/>
            </circle>
          )}
        </g>
      ))}

      {/* Nodes */}
      {visibleNodes.map((n, i) => (
        <g key={n.id} opacity={animStep >= i ? 1 : 0} transform={`translate(${n.x},${n.y})`}>
          <foreignObject x="-35" y="-25" width="70" height="50">
            <div className="flex flex-col items-center" style={{
              animation: animStep === i ? 'nodeAppear 0.4s ease-out' : 'none',
              background: n.color+'15', border: '1px solid '+n.color+'30',
              borderRadius: '12px', padding: '4px 6px', minWidth: '60px',
            }}>
              <span style={{fontSize:'10px',fontWeight:600,color:n.color}}>{n.label}</span>
              <span style={{fontSize:'8px',color:'#64748b'}}>{n.sub}</span>
            </div>
          </foreignObject>
        </g>
      ))}
    </svg>
  )
}

function ConcurrentProbe({ history, step }: { history: RouteAttempt[]; step: number }) {
  return (
    <div className="space-y-1.5">
      {history.map((h, i) => {
        const visible = step > i + 2 // after direct step
        const probed = step >= i + 3
        return (
          <div key={i} className={`flex items-center gap-2 p-2 rounded-lg transition-all duration-500 ${
            visible ? 'opacity-100 max-h-20' : 'opacity-0 max-h-0 overflow-hidden'
          } ${probed && h.success ? 'bg-emerald-500/5 border border-emerald-500/10' : probed ? 'bg-red-500/5 border border-red-500/10' : 'bg-slate-800/10'}`}>
            <div className={`w-1.5 h-1.5 rounded-full shrink-0 ${probed ? (h.success ? 'bg-emerald-400 animate-pulse' : 'bg-red-400') : 'bg-slate-600'}`} />
            <span className={`text-xs flex-1 truncate ${probed ? (h.success ? 'text-white' : 'text-slate-500') : 'text-slate-600'}`}>{h.nodeName}</span>
            {probed && <span className={`text-[10px] font-mono ${h.success?'text-emerald-400':'text-red-400'}`}>{fmtDur(h.latency)}</span>}
            {!probed && visible && (
              <div className="w-12 h-1 bg-slate-700 rounded-full overflow-hidden">
                <div className="h-full bg-blue-400 rounded-full animate-[scanBar_1.2s_ease-in-out_infinite]" style={{width:'40%'}}/>
              </div>
            )}
          </div>
        )
      })}
    </div>
  )
}

function copyLog(conn: ConnRecord) {
  const lines = [
    `=== PP-Proxy Connection Log ===`,
    `Domain: ${conn.domain}`,
    `Target: ${conn.target}`,
    `Node:   ${conn.currentNodeName}`,
    `Status: ${conn.status}`,
    `Latency: ${fmtDur(conn.latency)}`,
    `Speed:   ${fmtSpeed(conn.speedIn)}↓ ${fmtSpeed(conn.speedOut)}↑`,
    `Time:   ${fmtTime(conn.timestamp)}`,
    ``,
    `--- Route History (${conn.routeHistory?.length||0} steps) ---`,
  ]
  conn.routeHistory?.forEach((h,i) => {
    lines.push(`${i+1}. ${h.success?'✅':'❌'} ${h.nodeName}  ${h.latency>0?fmtDur(h.latency):''}`)
  })
  navigator.clipboard.writeText(lines.join('\n'))
}

function DetailModal({ conn, onClose }: { conn: ConnRecord; onClose: () => void }) {
  const [step, setStep] = useState(0)
  const history = conn.routeHistory || []
  const maxSteps = history.length + 3

  useEffect(() => {
    setStep(0)
    const t = setInterval(() => setStep(s => s < maxSteps ? s + 1 : s), 500)
    return () => clearInterval(t)
  }, [conn.id, maxSteps])

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center" onClick={onClose}>
      <div className="absolute inset-0 bg-black/85 backdrop-blur-sm" onClick={onClose}/>
      <div className="relative bg-slate-950 border border-slate-800 rounded-3xl p-0 w-full max-w-3xl mx-4 shadow-2xl max-h-[90vh] overflow-y-auto" onClick={e => e.stopPropagation()}
        style={{animation:'modalScaleIn 0.5s cubic-bezier(0.16,1,0.3,1)'}}>

        {/* Header bar */}
        <div className="sticky top-0 bg-slate-950/90 backdrop-blur-lg border-b border-slate-800 px-6 py-4 rounded-t-3xl z-10">
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-3">
              <div className={`w-3 h-3 rounded-full ${conn.status==='active'?'bg-emerald-400 shadow-[0_0_8px_rgba(0,212,170,0.5)] animate-pulse':'bg-slate-600'}`}/>
              <div>
                <h2 className="text-lg font-bold text-white">{conn.domain}</h2>
                <code className="text-[10px] text-slate-500">{conn.target}</code>
              </div>
            </div>
            <div className="flex items-center gap-2"><button onClick={() => copyLog(conn)} className="px-3 py-1.5 text-xs bg-slate-800 text-slate-400 rounded-lg hover:text-white hover:bg-slate-700 transition-colors">📋 复制日志</button><button onClick={onClose} className="w-8 h-8 rounded-full bg-slate-800 flex items-center justify-center text-slate-400 hover:text-white hover:bg-slate-700">✕</button></div>
          </div>
        </div>

        <div className="p-6 space-y-6">
          {/* Animated Flow Chart */}
          <div>
            <div className="text-[11px] font-semibold text-slate-400 uppercase tracking-wider mb-3 flex items-center gap-2">
              <span className="w-1 h-4 rounded-full bg-gradient-to-b from-blue-400 to-emerald-400"/>
              实时路由决策
            </div>
            <div className="bg-slate-900/50 border border-slate-800/50 rounded-2xl p-2 overflow-x-auto">
              <AnimatedFlow conn={conn} animStep={step} />
            </div>
          </div>

          {/* Concurrent Probe */}
          {history.length > 1 && (
            <div>
              <div className="text-[11px] font-semibold text-slate-400 uppercase tracking-wider mb-3 flex items-center gap-2">
                <span className="w-1 h-4 rounded-full bg-gradient-to-b from-amber-400 to-blue-400"/>
                并发节点探测
              </div>
              <div className="bg-slate-900/50 border border-slate-800/50 rounded-2xl p-4">
                <ConcurrentProbe history={history} step={step} />
              </div>
            </div>
          )}

          {/* Final stats */}
          <div className="grid grid-cols-4 gap-3">
            {[
              {l:'最终延迟',v:fmtDur(conn.latency),c:'text-white'},
              {l:'下载速度',v:fmtSpeed(conn.speedIn),c:'text-emerald-400'},
              {l:'上传速度',v:fmtSpeed(conn.speedOut),c:'text-blue-400'},
              {l:'使用节点',v:conn.currentNodeName?.slice(0,10)||'—',c:'text-white'},
            ].map(s => (
              <div key={s.l} className="p-3 bg-slate-800/30 rounded-xl text-center">
                <div className={`text-sm font-bold font-mono ${s.c} truncate`}>{s.v}</div>
                <div className="text-[10px] text-slate-500 mt-0.5">{s.l}</div>
              </div>
            ))}
          </div>
        </div>

        <div className="px-6 py-3 border-t border-slate-800 text-center text-[11px] text-slate-600">
          {conn.status==='active'?'🔵 实时连接' : `⏱ ${fmtTime(conn.timestamp)}`} · 路由 {history.length} 步 · {history.filter(h=>h.success).length} 成功
        </div>
      </div>

      <style>{`
        @keyframes modalScaleIn { from{opacity:0;transform:scale(0.9) translateY(30px)} to{opacity:1;transform:scale(1) translateY(0)} }
        @keyframes nodeAppear { from{opacity:0;transform:scale(0.5)} to{opacity:1;transform:scale(1)} }
        @keyframes scanBar { 0%{margin-left:0;width:30%} 50%{margin-left:30%;width:40%} 100%{margin-left:60%;width:30%} }
      `}</style>
    </div>
  )
}

export default function Connections() {
  const [conns, setConns] = useState<ConnRecord[]>([])
  const [selected, setSelected] = useState<ConnRecord|null>(null)
  const [paused, setPaused] = useState(false)
  const pollRef = useRef<ReturnType<typeof setInterval>|undefined>(undefined)

  const fetchConns = async () => {
    try {
      const token = localStorage.getItem('ssh_proxy_token')
      const res = await fetch('/api/connections', { headers: token ? { Authorization: `Bearer ${token}` } : {} })
      if (res.ok) setConns(await res.json())
    } catch {}
  }

  useEffect(() => { fetchConns(); if (!paused) pollRef.current = setInterval(fetchConns, 2000); return () => clearInterval(pollRef.current) }, [paused])
  const active = conns.filter(c => c.status === 'active')
  const recent = conns.filter(c => c.status === 'closed').slice(0, 50)

  return (
    <div className="animate-slide-up space-y-6">
      <div className="flex items-center justify-between">
        <div><h2 className="text-2xl font-bold text-white">连接监控</h2><p className="text-slate-400 text-sm mt-1">{active.length} 活跃 · {recent.length} 历史</p></div>
        <div className="flex gap-2">
          <button onClick={() => setPaused(!paused)} className={`px-3 py-1.5 text-xs rounded-lg border ${paused?'bg-amber-500/10 text-amber-400 border-amber-500/20':'bg-slate-800 text-slate-400 border-slate-700'}`}>{paused?'已暂停':'自动刷新'}</button>
          <button onClick={fetchConns} className="px-3 py-1.5 text-xs bg-slate-800 text-slate-400 rounded-lg border border-slate-700 hover:text-white">刷新</button>
        </div>
      </div>

      {conns.length === 0 ? (
        <div className="text-center py-20 text-slate-600">暂无连接，启动代理后自动显示</div>
      ) : (
        <div className="space-y-4">
          {active.length > 0 && (
            <div className="bg-slate-900 border border-slate-800 rounded-2xl overflow-hidden">
              <div className="grid grid-cols-7 gap-3 px-4 py-2.5 text-[10px] font-semibold text-slate-500 uppercase bg-slate-900/50 border-b border-slate-800">
                <div className="col-span-2">域名</div><div>节点</div><div className="text-center">延迟</div><div className="text-center">速度 ↓↑</div><div className="text-center">路由</div><div className="text-center">状态</div>
              </div>
              {active.map(c => (
                <div key={c.id} onClick={() => setSelected(c)} className="grid grid-cols-7 gap-3 px-4 py-2.5 items-center border-b border-slate-800/50 last:border-0 text-xs hover:bg-slate-800/30 cursor-pointer transition-colors">
                  <code className="col-span-2 text-slate-300 truncate">{c.domain}</code>
                  <span className="text-slate-400 truncate">{c.currentNodeName||'—'}</span>
                  <span className="text-center text-slate-500 font-mono">{c.latency>0?fmtDur(c.latency):'—'}</span>
                  <span className="text-center font-mono"><span className="text-emerald-400">{fmtSpeed(c.speedIn)}</span> <span className="text-blue-400">{fmtSpeed(c.speedOut)}</span></span>
                  <span className="text-center text-[10px] text-slate-500">{c.routeHistory?.length||0} 步</span>
                  <span className="inline-block w-1.5 h-1.5 rounded-full bg-emerald-400 animate-pulse mx-auto" />
                </div>
              ))}
            </div>
          )}
          {recent.length > 0 && (
            <div>
              <h3 className="text-xs font-semibold text-slate-500 uppercase tracking-wider mb-2 ml-1">历史记录</h3>
              <div className="bg-slate-900/40 border border-slate-800/50 rounded-2xl overflow-hidden">
                {recent.slice(0, 30).map(c => (
                  <div key={c.id} onClick={() => setSelected(c)} className="grid grid-cols-7 gap-3 px-4 py-2 items-center border-b border-slate-800/30 last:border-0 text-[11px] hover:bg-slate-800/20 cursor-pointer transition-colors opacity-60 hover:opacity-80">
                    <code className="col-span-2 text-slate-400 truncate">{c.domain}</code>
                    <span className="text-slate-500 truncate">{c.currentNodeName||'—'}</span>
                    <span className="text-center text-slate-500 font-mono">{c.latency>0?fmtDur(c.latency):'—'}</span>
                    <span className="text-center text-slate-500 font-mono">{fmtSpeed(c.speedIn)}</span>
                    <span className="text-center text-[10px] text-slate-600">{c.routeHistory?.length||0} 步</span>
                    <span className="text-center text-slate-500 text-[10px]">{fmtTime(c.timestamp)}</span>
                  </div>
                ))}
              </div>
            </div>
          )}
        </div>
      )}
      {selected && <DetailModal conn={selected} onClose={() => setSelected(null)} />}
    </div>
  )
}
