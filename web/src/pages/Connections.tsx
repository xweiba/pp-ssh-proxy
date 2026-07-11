import { useState, useEffect, useRef } from 'react'

interface RouteAttempt { node:string;nodeName:string;latency:number;success:boolean;timestamp:string }
interface ConnRecord { id:string;domain:string;currentNodeName:string;latency:number;speedIn:number;speedOut:number;status:string;target:string;timestamp:string;routeHistory:RouteAttempt[] }

function fmtDur(d: number) { if(d<1e6)return d>0?d+'ms':'—'; return (d/1e6).toFixed(1)+'ms' }
function fmtSpeed(mbps: number) { return mbps<1?(mbps*1000).toFixed(1)+'Kbps':mbps.toFixed(1)+'Mbps' }
function fmtTime(t: string) { return new Date(t).toLocaleTimeString() }

function DetailModal({ conn, onClose }: { conn: ConnRecord; onClose: () => void }) {
  const [step, setStep] = useState(0)
  const totalSteps = (conn.routeHistory?.length || 0) + 2

  useEffect(() => {
    setStep(0)
    const timer = setInterval(() => setStep(s => { if (s >= totalSteps) { clearInterval(timer); return s } return s + 1 }), 400)
    return () => clearInterval(timer)
  }, [conn.id, totalSteps])

  const history = conn.routeHistory || []
  const winnerIdx = history.map((h,i) => h.success ? i : -1).filter(i => i>=0).pop() ?? 0

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center" onClick={onClose}>
      <div className="absolute inset-0 bg-black/80 backdrop-blur-md" onClick={onClose} />
      <div className="relative bg-slate-900 border border-slate-700/50 rounded-3xl p-8 w-full max-w-2xl mx-4 shadow-2xl max-h-[90vh] overflow-y-auto" onClick={e => e.stopPropagation()} style={{animation:'modalIn 0.4s cubic-bezier(0.16,1,0.3,1)'}}>

        {/* Header */}
        <div className="flex items-center justify-between mb-8">
          <div>
            <div className="flex items-center gap-3 mb-1">
              <div className={`w-2.5 h-2.5 rounded-full ${conn.status==='active'?'bg-emerald-400 shadow-[0_0_8px_rgba(0,212,170,0.6)] animate-pulse':'bg-slate-600'}`} />
              <h2 className="text-xl font-bold text-white">{conn.domain}</h2>
            </div>
            <code className="text-xs text-slate-500">{conn.target}</code>
          </div>
          <button onClick={onClose} className="w-8 h-8 rounded-full bg-slate-800 flex items-center justify-center text-slate-400 hover:text-white hover:bg-slate-700 transition-all">✕</button>
        </div>

        {/* Routing Flow Animation */}
        <div className="mb-8">
          <div className="text-[11px] font-semibold text-slate-400 uppercase tracking-wider mb-5">智能路由决策流程</div>

          <div className="relative pl-8">
            {/* Vertical line */}
            <div className="absolute left-[13px] top-2 bottom-2 w-px bg-slate-700/50" />

            {/* Step 0: Request */}
            <FlowStep i={0} current={step} icon="📥" title="请求到达" desc={`SOCKS5 → Smart Router → ${conn.domain}`} />

            {/* Step 1: Cache check */}
            <FlowStep i={1} current={step} icon="🔍" title="域名缓存查询" desc="检查该域名之前的路由记录..." highlight={history.length > 0} />

            {/* Route attempts */}
            {history.map((h, i) => (
              <FlowStep key={i} i={i+2} current={step}
                icon={h.success ? '✅' : '❌'}
                title={`${h.nodeName}`}
                desc={h.success ? `连接成功 · 延迟 ${fmtDur(h.latency)}` : '连接失败 · 尝试下一个'}
                highlight={i === winnerIdx}
                success={h.success}
              />
            ))}
          </div>
        </div>

        {/* Concurrent testing visualization */}
        {history.length > 1 && (
          <div className="mb-8 p-5 bg-slate-800/30 rounded-2xl border border-slate-700/30">
            <div className="text-[11px] font-semibold text-slate-400 uppercase tracking-wider mb-4">并发节点探测</div>
            <div className="space-y-2">
              {history.map((h, i) => (
                <div key={i}
                  className={`flex items-center gap-3 p-2.5 rounded-xl transition-all duration-500 ${
                    step > i+1 ? (h.success ? 'bg-emerald-500/5 border border-emerald-500/10' : 'bg-red-500/5 border border-red-500/10 opacity-40') : 'bg-slate-800/20 opacity-0'
                  }`}
                  style={{ animation: step > i+1 ? `revealRow 0.4s ease-out ${(i)*0.1}s both` : 'none' }}>
                  <div className={`w-8 h-8 rounded-lg flex items-center justify-center text-sm shrink-0 ${
                    step > i+1 ? (h.success ? 'bg-emerald-500/10 text-emerald-400' : 'bg-red-500/10 text-red-400') : 'bg-slate-700'
                  }`}>
                    {step > i+1 ? (h.success ? '✓' : '✗') : '···'}
                  </div>
                  <div className="flex-1 min-w-0">
                    <div className="flex items-center justify-between">
                      <span className={`text-sm font-medium truncate ${step > i+1 ? (h.success ? 'text-white' : 'text-slate-500') : 'text-slate-600'}`}>{h.nodeName}</span>
                      {step > i+1 && (
                        <span className={`text-xs font-mono ${h.success ? 'text-emerald-400' : 'text-red-400'}`}>{fmtDur(h.latency)}</span>
                      )}
                    </div>
                    {step <= i+1 && step > i && (
                      <div className="mt-1.5 h-1 bg-slate-700 rounded-full overflow-hidden">
                        <div className="h-full bg-blue-400 rounded-full animate-[progress_1.5s_ease-in-out_infinite]" style={{width:'60%'}} />
                      </div>
                    )}
                  </div>
                </div>
              ))}
            </div>
          </div>
        )}

        {/* Stats */}
        <div className="grid grid-cols-4 gap-3 text-center">
          {[
            {l:'延迟',v:fmtDur(conn.latency),c:'text-white'},
            {l:'下载',v:fmtSpeed(conn.speedIn),c:'text-emerald-400'},
            {l:'上传',v:fmtSpeed(conn.speedOut),c:'text-blue-400'},
            {l:'节点',v:conn.currentNodeName?.slice(0,12)||'—',c:'text-white'},
          ].map(s => (
            <div key={s.l} className="p-3 bg-slate-800/30 rounded-xl">
              <div className={`text-lg font-bold font-mono ${s.c} truncate`}>{s.v}</div>
              <div className="text-[10px] text-slate-500 mt-1">{s.l}</div>
            </div>
          ))}
        </div>

        <div className="mt-6 pt-4 border-t border-slate-800/50 text-center text-[11px] text-slate-600">
          {conn.status==='active' ? '🔵 连接活跃中 · 实时更新' : `⏱ ${fmtTime(conn.timestamp)} 关闭`}
        </div>
      </div>
    </div>
  )
}

function FlowStep({i, current, icon, title, desc, highlight, success}: {i:number;current:number;icon:string;title:string;desc:string;highlight?:boolean;success?:boolean}) {
  const visible = current >= i
  return (
    <div className={`flex items-start gap-4 py-3 transition-all duration-500 ${visible?'opacity-100 translate-x-0':'opacity-0 -translate-x-4'}`}>
      <div className={`w-7 h-7 rounded-full flex items-center justify-center text-sm shrink-0 mt-0.5 transition-all duration-300 ${
        visible ? (success===false ? 'bg-red-500/20 text-red-400' : highlight ? 'bg-emerald-500/20 text-emerald-400 shadow-[0_0_12px_rgba(0,212,170,0.3)]' : 'bg-slate-700 text-slate-300') : 'bg-slate-800'
      }`}>
        {icon}
      </div>
      <div className="flex-1 min-w-0">
        <div className={`text-sm font-medium transition-colors ${visible ? (highlight ? 'text-emerald-400' : 'text-white') : 'text-slate-600'}`}>{title}</div>
        <div className="text-[11px] text-slate-500 mt-0.5">{desc}</div>
      </div>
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

  useEffect(() => {
    fetchConns()
    if (!paused) pollRef.current = setInterval(fetchConns, 2000)
    return () => clearInterval(pollRef.current)
  }, [paused])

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
