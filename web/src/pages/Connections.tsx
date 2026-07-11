import { useState, useEffect, useRef } from 'react'

interface ConnRecord { id:string;domain:string;currentNodeName:string;latency:number;speedIn:number;status:string;target:string;timestamp:string }

function fmtDur(d: number) { return d<1000?d+'ms':(d/1e6).toFixed(1)+'ms' }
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
  const recent = conns.filter(c => c.status === 'closed').slice(0, 50)

  return (
    <div className="animate-slide-up space-y-6">
      <div className="flex items-center justify-between">
        <div><h2 className="text-2xl font-bold text-white">连接监控</h2><p className="text-slate-400 text-sm mt-1">{active.length} 活跃 · {recent.length} 历史 (30s)</p></div>
        <div className="flex gap-2">
          <button onClick={() => setPaused(!paused)} className={`px-3 py-1.5 text-xs rounded-lg border ${paused?'bg-amber-500/10 text-amber-400 border-amber-500/20':'bg-slate-800 text-slate-400 border-slate-700'}`}>{paused?'已暂停':'自动刷新'}</button>
          <button onClick={fetchConns} className="px-3 py-1.5 text-xs bg-slate-800 text-slate-400 rounded-lg border border-slate-700 hover:text-white">刷新</button>
        </div>
      </div>

      {conns.length === 0 ? (
        <div className="text-center py-20 text-slate-600">暂无连接数据，启动代理后自动显示</div>
      ) : (
        <div className="space-y-4">
          {active.length > 0 && (
            <div className="bg-slate-900 border border-slate-800 rounded-2xl overflow-hidden">
              <div className="grid grid-cols-6 gap-3 px-4 py-2.5 text-[10px] font-semibold text-slate-500 uppercase bg-slate-900/50 border-b border-slate-800">
                <div className="col-span-2">域名</div><div>节点</div><div className="text-center">延迟</div><div className="text-center">速度</div><div className="text-center">状态</div>
              </div>
              {active.map(c => (
                <div key={c.id} onClick={() => setSelected(c)} className="grid grid-cols-6 gap-3 px-4 py-2.5 items-center border-b border-slate-800/50 last:border-0 text-xs hover:bg-slate-800/30 cursor-pointer">
                  <code className="col-span-2 text-slate-300 truncate">{c.domain}</code>
                  <span className="text-slate-400">{c.currentNodeName||'—'}</span>
                  <span className="text-center text-slate-500">{c.latency>0?fmtDur(c.latency):'—'}</span>
                  <span className="text-center text-emerald-400">{fmtSpeed(c.speedIn)}</span>
                  <span className="inline-block w-1.5 h-1.5 rounded-full bg-emerald-400 animate-pulse mx-auto" />
                </div>
              ))}
            </div>
          )}

          {recent.length > 0 && (
            <div>
              <h3 className="text-xs font-semibold text-slate-500 uppercase tracking-wider mb-2 ml-1">历史</h3>
              <div className="bg-slate-900/40 border border-slate-800/50 rounded-2xl overflow-hidden opacity-70">
                {recent.slice(0, 20).map(c => (
                  <div key={c.id} className="grid grid-cols-6 gap-3 px-4 py-2 items-center border-b border-slate-800/30 last:border-0 text-[11px]">
                    <code className="col-span-2 text-slate-500 truncate">{c.domain}</code>
                    <span className="text-slate-600">{c.currentNodeName||'—'}</span>
                    <span className="text-center text-slate-600">{c.latency>0?fmtDur(c.latency):'—'}</span>
                    <span className="text-center text-slate-600">{fmtSpeed(c.speedIn)}</span>
                    <span className="text-center text-slate-600 font-mono text-[10px]">{fmtTime(c.timestamp)}</span>
                  </div>
                ))}
              </div>
            </div>
          )}
        </div>
      )}

      {selected && (
        <div className="fixed inset-0 z-50 flex items-center justify-center" onClick={() => setSelected(null)}>
          <div className="absolute inset-0 bg-black/70 backdrop-blur-sm" />
          <div className="relative bg-slate-900 border border-slate-700 rounded-2xl p-6 w-full max-w-sm mx-4" onClick={e => e.stopPropagation()}>
            <div className="flex items-center justify-between mb-4"><h3 className="text-lg font-bold text-white">{selected.domain}</h3><button onClick={() => setSelected(null)} className="text-slate-500 hover:text-white">✕</button></div>
            <div className="space-y-3 text-sm">
              <div><span className="text-slate-500">目标:</span> <code className="text-slate-300">{selected.target}</code></div>
              <div><span className="text-slate-500">节点:</span> <span className="text-white">{selected.currentNodeName||'—'}</span></div>
              <div><span className="text-slate-500">延迟:</span> <span className="text-white">{selected.latency>0?fmtDur(selected.latency):'—'}</span></div>
              <div><span className="text-slate-500">速度:</span> <span className="text-emerald-400">{fmtSpeed(selected.speedIn)}</span></div>
              <div><span className="text-slate-500">时间:</span> <span className="text-slate-400">{fmtTime(selected.timestamp)}</span></div>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}
