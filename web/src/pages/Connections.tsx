import { useState, useEffect, useRef } from 'react'

interface RouteAttempt { node:string;nodeName:string;latency:number;success:boolean;timestamp:string }
interface ConnRecord { id:string;domain:string;currentNodeName:string;latency:number;speedIn:number;speedOut:number;status:string;target:string;timestamp:string;routeHistory:RouteAttempt[] }

function fmtDur(d: number) { if(d<1e6)return d>0?d+'ms':'—'; return (d/1e6).toFixed(1)+'ms' }
function fmtSpeed(mbps: number) { return mbps<1?(mbps*1000).toFixed(1)+'Kbps':mbps.toFixed(1)+'Mbps' }
function fmtTime(t: string) { return new Date(t).toLocaleTimeString() }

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
  const recent = conns.filter(c => c.status === 'closed').slice(0, 80)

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

      {/* Detail Modal with animation */}
      {selected && (
        <div className="fixed inset-0 z-50 flex items-center justify-center" onClick={() => setSelected(null)}>
          <div className="absolute inset-0 bg-black/70 backdrop-blur-sm animate-[fadeIn_0.2s_ease-out]" onClick={() => setSelected(null)} />
          <div className="relative bg-slate-900 border border-slate-700 rounded-2xl p-6 w-full max-w-md mx-4 shadow-2xl animate-[slideIn_0.25s_ease-out] max-h-[85vh] overflow-y-auto" onClick={e => e.stopPropagation()}>
            <div className="flex items-center justify-between mb-5">
              <h3 className="text-lg font-bold text-white truncate">{selected.domain}</h3>
              <button onClick={() => setSelected(null)} className="p-1 rounded-lg text-slate-500 hover:text-white hover:bg-slate-800 transition-colors">✕</button>
            </div>

            {/* Connection info */}
            <div className="grid grid-cols-2 gap-3 mb-5 text-sm">
              <div className="p-3 bg-slate-800/50 rounded-xl"><div className="text-[10px] text-slate-500 mb-0.5">目标</div><code className="text-slate-300 text-xs break-all">{selected.target}</code></div>
              <div className="p-3 bg-slate-800/50 rounded-xl"><div className="text-[10px] text-slate-500 mb-0.5">当前节点</div><span className="text-white">{selected.currentNodeName||'—'}</span></div>
              <div className="p-3 bg-slate-800/50 rounded-xl"><div className="text-[10px] text-slate-500 mb-0.5">延迟</div><span className="text-white font-mono">{fmtDur(selected.latency)}</span></div>
              <div className="p-3 bg-slate-800/50 rounded-xl"><div className="text-[10px] text-slate-500 mb-0.5">速度</div><span className="text-emerald-400 font-mono">{fmtSpeed(selected.speedIn)} ↓ {fmtSpeed(selected.speedOut)} ↑</span></div>
            </div>

            {/* Route path visualization */}
            <div>
              <div className="text-[10px] text-slate-500 uppercase tracking-wider mb-3 font-semibold">路由路径</div>
              {selected.routeHistory && selected.routeHistory.length > 0 ? (
                <div className="space-y-0">
                  {selected.routeHistory.map((step, i) => (
                    <div key={i} className="flex items-center gap-3 py-2.5 border-b border-slate-800/30 last:border-0">
                      {/* Step number + line */}
                      <div className="flex flex-col items-center">
                        <div className={`w-2 h-2 rounded-full ${step.success?'bg-emerald-400':'bg-red-400'}`} />
                        {i < selected.routeHistory.length-1 && <div className="w-px h-6 bg-slate-700 mt-0.5" />}
                      </div>
                      {/* Step info */}
                      <div className="flex-1">
                        <div className="flex items-center justify-between">
                          <span className={`text-sm font-medium ${step.success?'text-white':'text-slate-400'}`}>{step.nodeName}</span>
                          <span className={`text-[10px] px-2 py-0.5 rounded-full font-medium ${step.success?'bg-emerald-500/10 text-emerald-400':'bg-red-500/10 text-red-400'}`}>
                            {step.success ? '成功' : '失败'}
                          </span>
                        </div>
                        <div className="flex items-center gap-3 mt-0.5 text-[10px] text-slate-500">
                          {step.latency > 0 && <span>延迟: {fmtDur(step.latency)}</span>}
                          {step.timestamp && <span>{fmtTime(step.timestamp)}</span>}
                        </div>
                      </div>
                    </div>
                  ))}
                </div>
              ) : (
                <p className="text-sm text-slate-600 py-4 text-center">无路由记录</p>
              )}
            </div>

            <div className="mt-4 pt-3 border-t border-slate-800 text-[10px] text-slate-600">
              {selected.status === 'active' ? '🟢 活跃连接' : `⏱ 已于 ${fmtTime(selected.timestamp)} 关闭`}
            </div>
          </div>
        </div>
      )}

      <style>{`
        @keyframes fadeIn { from { opacity: 0 } to { opacity: 1 } }
        @keyframes slideIn { from { opacity:0; transform:translateY(20px) scale(0.95) } to { opacity:1; transform:translateY(0) scale(1) } }
      `}</style>
    </div>
  )
}
