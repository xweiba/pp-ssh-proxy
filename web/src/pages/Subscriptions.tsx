import { useState, useEffect } from 'react'
import { Subscription } from '../types'
import { subApi } from '../api/client'

export default function Subscriptions() {
  const [subs, setSubs] = useState<Subscription[]>([])
  const [subUrl, setSubUrl] = useState('')
  const [subName, setSubName] = useState('')
  const [subMsg, setSubMsg] = useState<{ok:boolean;text:string}|null>(null)
  const [importing, setImporting] = useState(false)

  const fetchSubs = async () => { try { setSubs(await subApi.list()) } catch {} }
  useEffect(() => { fetchSubs() }, [])

  const handleImport = async () => {
    if (!subUrl) return; setImporting(true); setSubMsg(null)
    try {
      const r = await subApi.importSub(subUrl, '', subName)
      setSubMsg({ok:true,text:`${r.total}个节点，新增${r.imported}，更新${r.updated}`})
      setSubUrl(''); setSubName(''); fetchSubs()
    } catch (err) { setSubMsg({ok:false,text:err instanceof Error?err.message:'导入失败'})
    } finally { setImporting(false) }
  }

  const handleRefresh = async (id: string) => {
    try { await subApi.refreshSub(id); fetchSubs() } catch {}
  }

  const handleDelete = async (id: string) => {
    if (!confirm('删除此订阅？节点将保留但取消关联')) return
    try { await subApi.deleteSub(id, false); fetchSubs() } catch {}
  }

  return (
    <div className="animate-slide-up space-y-6">
      <div className="flex items-center justify-between">
        <div><h2 className="text-2xl font-bold text-white">订阅管理</h2><p className="text-slate-400 text-sm mt-1">{subs.length} 个订阅</p></div>
      </div>

      <div className="bg-slate-900 border border-slate-800 rounded-2xl p-6 space-y-4">
        <h3 className="text-xs font-semibold text-slate-400 uppercase tracking-wider">添加订阅</h3>
        <div className="flex gap-2">
          <input value={subName} onChange={e => setSubName(e.target.value)} placeholder="订阅名称" className="w-36 px-3 py-2.5 bg-slate-800 border border-slate-700 rounded-xl text-sm text-white placeholder:text-slate-500 focus:outline-none focus:ring-2 focus:ring-emerald-500/30" />
          <input value={subUrl} onChange={e => setSubUrl(e.target.value)} placeholder="订阅 URL (支持 Clash / base64 / SIP008 等)" className="flex-1 px-3 py-2.5 bg-slate-800 border border-slate-700 rounded-xl text-sm text-white placeholder:text-slate-500 focus:outline-none focus:ring-2 focus:ring-emerald-500/30 font-mono" />
          <button onClick={handleImport} disabled={importing||!subUrl}
            className="px-5 py-2.5 bg-emerald-500 text-white rounded-xl text-sm font-medium hover:bg-emerald-600 disabled:opacity-40">{importing?'导入中...':'导入'}</button>
        </div>
        {subMsg && <div className={`text-xs font-medium p-2.5 rounded-lg ${subMsg.ok?'bg-emerald-500/10 text-emerald-400':'bg-red-500/10 text-red-400'}`}>{subMsg.text}</div>}
        <p className="text-[11px] text-slate-600">支持 Clash 订阅链接、base64 编码、SIP008 等格式。粘贴单个节点链接请到「节点管理 → 添加节点 → 快速导入」</p>
      </div>

      {subs.length === 0 ? (
        <div className="text-center py-16 text-slate-600">暂无订阅，添加订阅地址自动导入节点</div>
      ) : (
        <div className="space-y-3">
          {subs.map(s => (
            <div key={s.id} className="bg-slate-900 border border-slate-800 rounded-2xl p-5 hover:border-slate-700/50">
              <div className="flex items-start justify-between mb-2">
                <div>
                  <h3 className="text-base font-semibold text-white">{s.name}</h3>
                  <p className="text-xs text-slate-500 font-mono mt-0.5 truncate max-w-lg">{s.url}</p>
                </div>
                <div className="flex items-center gap-2">
                  <button onClick={() => handleRefresh(s.id)} className="px-3 py-1.5 text-xs text-blue-400 hover:bg-slate-800 rounded-lg">刷新</button>
                  <button onClick={() => handleDelete(s.id)} className="px-3 py-1.5 text-xs text-red-400 hover:bg-slate-800 rounded-lg">删除</button>
                </div>
              </div>
              <div className="flex items-center gap-4 text-xs text-slate-500 mt-3 pt-3 border-t border-slate-800/50">
                <span>{s.nodeCount} 节点</span>
                <span className="font-mono">ID: {s.id.slice(0,12)}</span>
                <span>上次刷新: {new Date(s.lastFetched).toLocaleString()}</span>
              </div>
            </div>
          ))}
        </div>
      )}
    </div>
  )
}
