import { useState, useEffect } from 'react'
import { Page } from '../types'
import { getToken } from '../api/client'

interface Override { domain: string; node: string }
interface RulesProps { onNavigate: (page: Page) => void }

export default function Rules({}: RulesProps) {
  const [overrides, setOverrides] = useState<Override[]>([])
  const [newDomain, setNewDomain] = useState('')
  const [newNode, setNewNode] = useState('direct')
  const [proxies, setProxies] = useState<{id:string;name:string}[]>([])
  const [loading, setLoading] = useState(true)

  const token = getToken()
  const headers: Record<string,string> = token ? { Authorization: `Bearer ${token}` } : {}

  const fetchOverrides = async () => {
    try {
      const [ovRes, pRes] = await Promise.all([
        fetch('/api/routes/overrides', { headers }),
        fetch('/api/proxies', { headers }),
      ])
      if (ovRes.ok) setOverrides(await ovRes.json())
      if (pRes.ok) setProxies(await pRes.json())
    } catch {} finally { setLoading(false) }
  }

  useEffect(() => { fetchOverrides() }, [])

  const addOverride = async () => {
    if (!newDomain) return
    await fetch('/api/routes/overrides', {
      method: 'POST', headers: { ...headers, 'Content-Type': 'application/json' },
      body: JSON.stringify({ domain: newDomain, node: newNode }),
    })
    setNewDomain(''); fetchOverrides()
  }

  const removeOverride = async (domain: string) => {
    await fetch(`/api/routes/overrides?domain=${encodeURIComponent(domain)}`, { method: 'DELETE', headers })
    fetchOverrides()
  }

  if (loading) return <div className="flex items-center justify-center h-64 text-slate-500">加载中...</div>

  return (
    <div className="animate-slide-up max-w-3xl">
      <h2 className="text-2xl font-bold text-white tracking-tight mb-1">规则管理</h2>
      <p className="text-slate-400 text-sm mb-8">域名路由覆盖 & 智能路由设置</p>

      <div className="space-y-6">
        {/* Add override */}
        <div className="bg-slate-900 border border-slate-800 rounded-2xl p-6">
          <h3 className="text-xs font-semibold text-slate-400 uppercase tracking-wider mb-4">添加域名覆盖</h3>
          <div className="flex items-center gap-3">
            <input value={newDomain} onChange={e => setNewDomain(e.target.value)}
              placeholder="google.com 或 *.twitter.com" onKeyDown={e => e.key === 'Enter' && addOverride()}
              className="flex-1 px-3.5 py-2.5 bg-slate-800/70 border border-slate-700 rounded-xl text-sm text-white placeholder:text-slate-500 focus:outline-none focus:ring-2 focus:ring-emerald-500/30" />
            <select value={newNode} onChange={e => setNewNode(e.target.value)}
              className="px-3 py-2.5 bg-slate-800 border border-slate-700 rounded-xl text-sm text-white focus:outline-none focus:ring-2 focus:ring-emerald-500/30">
              <option value="direct">直连</option>
              <option value="auto">智能路由</option>
              {proxies.map(p => <option key={p.id} value={p.id}>{p.name}</option>)}
            </select>
            <button onClick={addOverride}
              className="px-4 py-2.5 bg-emerald-500 text-white rounded-xl text-sm font-medium hover:bg-emerald-600 transition-colors">添加</button>
          </div>
          <p className="text-[11px] text-slate-600 mt-2 ml-1">"默认" 是指首次尝试的建议，智能路由会在失败时自动切换</p>
        </div>

        {/* Override list */}
        <div className="bg-slate-900 border border-slate-800 rounded-2xl overflow-hidden">
          <div className="px-6 py-3 text-[11px] font-semibold text-slate-500 uppercase tracking-wider bg-slate-900/50 border-b border-slate-800 grid grid-cols-3">
            <div>域名</div><div>路由</div><div></div>
          </div>
          {overrides.length === 0 ? (
            <div className="px-6 py-8 text-center text-sm text-slate-600">暂无规则，添加域名覆盖来控制特定域名的路由</div>
          ) : (
            overrides.map(o => (
              <div key={o.domain} className="grid grid-cols-3 px-6 py-3.5 items-center border-b border-slate-800/50 last:border-0 hover:bg-slate-800/30">
                <code className="text-sm text-slate-300">{o.domain}</code>
                <span className={`text-xs px-2.5 py-1 rounded-lg inline-block w-fit font-medium ${
                  o.node === 'direct' ? 'bg-blue-500/10 text-blue-400' :
                  o.node === 'auto' ? 'bg-emerald-500/10 text-emerald-400' :
                  'bg-purple-500/10 text-purple-400'}`}>
                  {o.node === 'direct' ? '直连' : o.node === 'auto' ? '智能路由' : (proxies.find(p=>p.id===o.node)?.name || o.node)}
                </span>
                <div className="flex justify-end">
                  <button onClick={() => removeOverride(o.domain)}
                    className="text-xs text-slate-500 hover:text-red-400 transition-colors">删除</button>
                </div>
              </div>
            ))
          )}
        </div>
      </div>
    </div>
  )
}
