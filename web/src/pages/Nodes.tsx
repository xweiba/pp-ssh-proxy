import { useState, useEffect } from 'react'
import { Page, Server, Subscription } from '../types'
import { useServers } from '../hooks/useServers'
import { serversApi, subApi } from '../api/client'
import ConfirmDialog from '../components/ConfirmDialog'

interface Props { onNavigate: (page: Page, editId?: string, subPage?: string) => void }

export default function Nodes({ onNavigate }: Props) {
  const { servers, loading, refetch } = useServers()
  const [testing, setTesting] = useState<string|null>(null)
  const [testResults, setTestResults] = useState<Record<string,{ok:boolean;msg:string}>>({})
  const [confirmDelete, setConfirmDelete] = useState<string|null>(null)
  const [speedResults, setSpeedResults] = useState<Record<string,{reachable:boolean,latency:number}>>({})
  const [subs, setSubs] = useState<Subscription[]>([])
  const [filterProto, setFilterProto] = useState('')
  const [filterSub, setFilterSub] = useState('')
  const [filterName, setFilterName] = useState('')

  useEffect(() => { subApi.list().then(setSubs).catch(()=>{}) }, [])

  const protoLabel = (p: string) => ({ssh:'SSH',ss:'SS',vmess:'VMess',trojan:'Trojan',http:'HTTP',socks5:'SOCKS5'}[p]||p||'SSH')
  const subLabel = (id: string) => subs.find(x => x.id === id)?.name || id.slice(0,8)

  const handleSpeedTest = async (id: string) => {
    try {
      const token = localStorage.getItem('ssh_proxy_token')
      const res = await fetch(`/api/speed/${id}`, { headers: token ? { Authorization: `Bearer ${token}` } : {} })
      const data = await res.json()
      setSpeedResults(p => ({...p, [id]: data}))
    } catch {}
  }

  const handleTest = async (id: string) => {
    setTesting(id)
    try { const r = await serversApi.test(id); setTestResults(p=>({...p,[id]:{ok:r.success,msg:r.success?'OK':(r.error||'失败')}})) }
    catch (err) { setTestResults(p=>({...p,[id]:{ok:false,msg:err instanceof Error?err.message:'错误'}})) }
    finally { setTesting(null) }
  }

  const handleDelete = async (id: string) => {
    try { await serversApi.delete(id); setConfirmDelete(null); refetch() } catch {}
  }

  // Filter servers
  const filtered = servers.filter(s => {
    if (filterProto && s.protocol !== filterProto) return false
    if (filterSub && s.subscriptionId !== filterSub) return false
    if (filterName && !s.name.toLowerCase().includes(filterName.toLowerCase()) && !s.host.includes(filterName)) return false
    return true
  })

  if (loading) return <div className="flex items-center justify-center h-64 text-slate-500">加载中...</div>

  return (
    <div className="animate-slide-up space-y-4">
      <div className="flex items-center justify-between">
        <div><h2 className="text-2xl font-bold text-white">节点管理</h2><p className="text-slate-400 text-sm mt-1">{filtered.length}/{servers.length} 个节点</p></div>
        <button onClick={() => onNavigate('nodes', undefined, 'server-editor')}
          className="flex items-center gap-2 px-4 py-2.5 bg-emerald-500 text-white rounded-xl text-sm font-medium hover:bg-emerald-600">+ 添加节点</button>
      </div>

      {/* Filter bar */}
      <div className="flex items-center gap-2 flex-wrap">
        <input value={filterName} onChange={e => setFilterName(e.target.value)} placeholder="搜索名称/地址..."
          className="w-48 px-3 py-2 bg-slate-900 border border-slate-700 rounded-lg text-xs text-white placeholder:text-slate-500 focus:outline-none focus:ring-2 focus:ring-emerald-500/30" />
        <select value={filterProto} onChange={e => setFilterProto(e.target.value)}
          className="px-3 py-2 bg-slate-900 border border-slate-700 rounded-lg text-xs text-slate-300 focus:outline-none focus:ring-2 focus:ring-emerald-500/30">
          <option value="">全部协议</option>
          <option value="ssh">SSH</option><option value="ss">Shadowsocks</option>
          <option value="vmess">VMess</option><option value="trojan">Trojan</option>
          <option value="http">HTTP</option><option value="socks5">SOCKS5</option>
        </select>
        <select value={filterSub} onChange={e => setFilterSub(e.target.value)}
          className="px-3 py-2 bg-slate-900 border border-slate-700 rounded-lg text-xs text-slate-300 focus:outline-none focus:ring-2 focus:ring-emerald-500/30">
          <option value="">全部来源</option>
          <option value="">手动添加</option>
          {subs.map(s => <option key={s.id} value={s.id}>{s.name}</option>)}
        </select>
        {(filterProto||filterSub||filterName) && (
          <button onClick={() => {setFilterProto('');setFilterSub('');setFilterName('')}}
            className="px-2 py-2 text-[10px] text-slate-500 hover:text-slate-300">清除过滤</button>
        )}
      </div>

      {filtered.length === 0 ? (
        <div className="text-center py-16 text-slate-600">{servers.length===0?'暂无节点，前往「订阅」导入或手动添加':'无匹配节点'}</div>
      ) : (
        <div className="bg-slate-900 border border-slate-800 rounded-2xl overflow-hidden">
          <div className="grid grid-cols-12 gap-3 px-5 py-2.5 text-[10px] font-semibold text-slate-500 uppercase bg-slate-900/50 border-b border-slate-800">
            <div className="col-span-3">名称</div><div className="col-span-1">协议</div><div className="col-span-2">地址</div><div className="col-span-1">来源</div><div className="col-span-2">状态</div><div className="col-span-3">操作</div>
          </div>
          {filtered.map((s: Server) => {
            const r = testResults[s.id]
            const isSub = !!s.subscriptionId
            return (
              <div key={s.id} className={`grid grid-cols-12 gap-3 px-5 py-3 items-center border-b border-slate-800/50 last:border-0 hover:bg-slate-800/30 ${s.stale?'opacity-40':''}`}>
                <div className="col-span-3"><p className="text-sm font-medium text-white truncate">{s.name}{s.stale?<span className="text-[10px] text-amber-400 ml-1">[失效]</span>:''}</p></div>
                <div className="col-span-1"><span className="text-[10px] px-1.5 py-0.5 rounded bg-slate-800 text-slate-400">{protoLabel(s.protocol||'ssh')}</span></div>
                <div className="col-span-2"><code className="text-xs text-slate-300 truncate">{s.host}:{s.port}</code></div>
                <div className="col-span-1"><span className="text-[10px] text-slate-500">{isSub?subLabel(s.subscriptionId!):'手动'}</span></div>
                <div className="col-span-2">{testing===s.id?<span className="text-xs text-slate-400">...</span>:r?<span className={`text-xs ${r.ok?'text-emerald-400':'text-red-400'}`}>{r.msg}</span>:speedResults[s.id]?.reachable?<span className="text-xs text-emerald-400">{speedResults[s.id].latency}ms</span>:<span className="text-xs text-slate-600">—</span>}</div>
                <div className="col-span-3 flex gap-1">
                  <button onClick={() => handleTest(s.id)} disabled={testing===s.id} className="px-2 py-1 text-xs text-slate-400 hover:text-blue-400 hover:bg-slate-700 rounded">测试</button>
                  <button onClick={() => handleSpeedTest(s.id)} className="px-2 py-1 text-xs text-slate-400 hover:text-emerald-400 hover:bg-slate-700 rounded">测速</button>
                  {isSub ? (
                    <span className="px-2 py-1 text-xs text-slate-600">订阅节点</span>
                  ) : (
                    <button onClick={() => onNavigate('nodes', s.id, 'server-editor')} className="px-2 py-1 text-xs text-slate-400 hover:text-white hover:bg-slate-700 rounded">编辑</button>
                  )}
                  <button onClick={() => setConfirmDelete(s.id)} className="px-2 py-1 text-xs text-slate-400 hover:text-red-400 hover:bg-slate-700 rounded">删除</button>
                </div>
              </div>
            )
          })}
        </div>
      )}

      {confirmDelete && <ConfirmDialog title="删除节点" message="确定删除？" confirmLabel="删除" danger onConfirm={() => handleDelete(confirmDelete)} onCancel={() => setConfirmDelete(null)} />}
    </div>
  )
}
