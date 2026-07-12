import { useState, useEffect } from 'react'
import { Page } from '../types'
import { serversApi, subApi } from '../api/client'
import { useServers } from '../hooks/useServers'

interface Props { serverId?: string; onNavigate: (page: Page) => void }

const PROTOCOLS = [
  { value: 'ssh', label: 'SSH' },
  { value: 'ssh-chain', label: 'SSH 多级代理' },
  { value: 'ss', label: 'Shadowsocks' },
  { value: 'vmess', label: 'VMess' },
  { value: 'trojan', label: 'Trojan' },
  { value: 'vless', label: 'VLESS' },
  { value: 'hysteria2', label: 'Hysteria2' },
  { value: 'anytls', label: 'AnyTLS' },
  { value: 'http', label: 'HTTP Proxy' },
  { value: 'socks5', label: 'SOCKS5 Proxy' },
]

const empty = {
  name: '', protocol: 'ssh', host: '', port: 22, user: 'root',
  authMethod: 'password', password: '', keyPath: '', keyContent: '', passphrase: '',
  method: '', network: '', path: '', hostHeader: '', tls: false, skipCertVerify: false,
  chainNodes: [] as string[],
}

export default function ServerEditor({ serverId, onNavigate }: Props) {
  const { servers, refetch } = useServers()
  const [form, setForm] = useState(empty)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [showPw, setShowPw] = useState(false)
  const [pasteRaw, setPasteRaw] = useState('')
  const [pasteMsg, setPasteMsg] = useState<string | null>(null)
  const isEdit = !!serverId

  useEffect(() => {
    if (serverId && servers.length > 0) {
      const s = servers.find(x => x.id === serverId)
      if (s) setForm({
        name: s.name, protocol: s.protocol || 'ssh', host: s.host, port: s.port,
        user: s.user || 'root', authMethod: s.authMethod || 'password',
        password: s.password || '', keyPath: s.keyPath || '', keyContent: s.keyContent || '',
        passphrase: s.passphrase || '', method: s.method || '',
        network: s.network || '', path: s.path || '', hostHeader: s.hostHeader || '',
        tls: s.tls || false, skipCertVerify: s.skipCertVerify || false,
        chainNodes: s.chainNodes || [],
      })
    }
  }, [serverId, servers])

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault(); setError(null); setSaving(true)
    try {
      if (isEdit && serverId) await serversApi.update(serverId, form)
      else await serversApi.create(form)
      await refetch(); onNavigate('nodes')
    } catch (err) { setError(err instanceof Error ? err.message : '保存失败')
    } finally { setSaving(false) }
  }

  const handlePasteParse = async () => {
    if (!pasteRaw.trim()) return; setPasteMsg(null)
    try {
      const r = await subApi.importSub('', pasteRaw)
      setPasteMsg(`解析成功: ${r.total} 个节点已导入`)
      setPasteRaw('')
      refetch()
    } catch (err) { setPasteMsg(err instanceof Error ? err.message : '解析失败') }
  }

  const toggleChainNode = (id: string) => {
    const nodes = form.chainNodes.includes(id)
      ? form.chainNodes.filter(x => x !== id)
      : [...form.chainNodes, id]
    setForm({ ...form, chainNodes: nodes })
  }

  const sshServers = servers.filter(s => s.protocol === 'ssh' || s.protocol === 'ssh-chain')

  const ic = "w-full px-3.5 py-2.5 bg-slate-800/70 border border-slate-700 rounded-xl text-sm text-white placeholder:text-slate-500 focus:outline-none focus:ring-2 focus:ring-emerald-500/30 transition-all font-mono"

  return (
    <div className="max-w-2xl animate-slide-up">
      <div className="flex items-center gap-4 mb-8">
        <button onClick={() => onNavigate('nodes')} className="p-2 rounded-lg text-slate-500 hover:text-slate-300 hover:bg-slate-800"><svg className="w-5 h-5" fill="none" viewBox="0 0 24 24" stroke="currentColor"><path strokeLinecap="round" strokeLinejoin="round" strokeWidth={1.5} d="M10.5 19.5L3 12m0 0l7.5-7.5M3 12h18" /></svg></button>
        <div><h2 className="text-2xl font-bold text-white">{isEdit ? '编辑节点' : '添加节点'}</h2><p className="text-slate-400 text-sm mt-1">配置代理节点</p></div>
      </div>

      <form onSubmit={handleSubmit} className="space-y-6">
        {/* Paste parse */}
        {!isEdit && (
          <div className="bg-slate-900 border border-slate-800 rounded-2xl p-6 space-y-3">
            <h3 className="text-xs font-semibold text-slate-400 uppercase tracking-wider">快速导入</h3>
            <textarea value={pasteRaw} onChange={e => setPasteRaw(e.target.value)}
              placeholder="粘贴 Clash YAML / base64 / ss:// / vmess:// / trojan:// 等配置内容..."
              rows={3} className="w-full px-3.5 py-2.5 bg-slate-800 border border-slate-700 rounded-xl text-xs text-white placeholder:text-slate-500 focus:outline-none focus:ring-2 focus:ring-emerald-500/30 resize-none font-mono" />
            <div className="flex items-center gap-3">
              <button type="button" onClick={handlePasteParse} disabled={!pasteRaw.trim()}
                className="px-4 py-2 bg-emerald-500 text-white rounded-xl text-sm font-medium hover:bg-emerald-600 disabled:opacity-40">解析并导入</button>
              {pasteMsg && <span className={`text-xs ${pasteMsg.includes('成功')?'text-emerald-400':'text-red-400'}`}>{pasteMsg}</span>}
            </div>
          </div>
        )}

        {/* Protocol selector */}
        <div className="bg-slate-900 border border-slate-800 rounded-2xl p-6 space-y-4">
          <h3 className="text-xs font-semibold text-slate-400 uppercase tracking-wider">协议类型</h3>
          <div className="grid grid-cols-4 gap-2">
            {PROTOCOLS.map(pt => (
              <button key={pt.value} type="button" onClick={() => setForm({...form, protocol: pt.value})}
                className={`py-3 px-2 rounded-xl text-xs font-medium transition-all border ${form.protocol===pt.value?'bg-emerald-500/10 text-emerald-400 border-emerald-500/30':'bg-slate-800 text-slate-400 border-slate-700 hover:border-slate-500'}`}>{pt.label}</button>
            ))}
          </div>
        </div>

        <div className="bg-slate-900 border border-slate-800 rounded-2xl p-6 space-y-4">
          {/* Name */}
          <div><label className="block text-xs font-medium text-slate-400 mb-1.5 ml-1">名称</label><input type="text" value={form.name} onChange={e => setForm({...form, name: e.target.value})} placeholder="节点名称" className={ic} required /></div>

          {/* SSH Chain: show multi-select of SSH servers */}
          {form.protocol === 'ssh-chain' ? (
            <div>
              <label className="block text-xs font-medium text-slate-400 mb-2 ml-1">选择 SSH 节点（按顺序，第一个为入口）</label>
              {sshServers.length === 0 ? (
                <p className="text-xs text-amber-400 p-3 bg-amber-500/10 rounded-xl">请先添加 SSH 节点，然后在这里组成链式代理</p>
              ) : (
                <div className="space-y-1 max-h-60 overflow-y-auto">
                  {sshServers.map(s => (
                    <label key={s.id} className={`flex items-center gap-2 p-2.5 rounded-lg cursor-pointer transition-colors ${form.chainNodes.includes(s.id)?'bg-emerald-500/10 border border-emerald-500/30':'bg-slate-800/50 border border-slate-700/50 hover:bg-slate-800'}`}>
                      <input type="checkbox" checked={form.chainNodes.includes(s.id)} onChange={() => toggleChainNode(s.id)} className="rounded" />
                      <span className="text-sm text-white">{s.name}</span>
                      <code className="text-[10px] text-slate-500">{s.host}:{s.port}</code>
                      {form.chainNodes.includes(s.id) && (
                        <span className="text-[10px] text-emerald-400 ml-auto">#{form.chainNodes.indexOf(s.id)+1}</span>
                      )}
                    </label>
                  ))}
                </div>
              )}
              {form.chainNodes.length > 1 && (
                <div className="mt-3 p-3 bg-slate-800/50 rounded-xl">
                  <p className="text-xs text-slate-400">
                    链路: 本地 → {form.chainNodes.map((id, i) => {
                      const s = sshServers.find(x => x.id === id)
                      return <span key={id}><span className="text-white">{s?.name||id}</span>{i < form.chainNodes.length-1 ? ' → ' : ''}</span>
                    })} → 互联网
                  </p>
                </div>
              )}
            </div>
          ) : (
            <>
              {/* Host + Port */}
              <div className="grid grid-cols-3 gap-4">
                <div className="col-span-2"><label className="block text-xs font-medium text-slate-400 mb-1.5 ml-1">主机地址</label><input type="text" value={form.host} onChange={e => setForm({...form, host: e.target.value})} className={ic} required /></div>
                <div><label className="block text-xs font-medium text-slate-400 mb-1.5 ml-1">端口</label><input type="number" value={form.port} onChange={e => setForm({...form, port: parseInt(e.target.value)||443})} className={ic} /></div>
              </div>
            </>
          )}

          {/* SSH */}
          {form.protocol==='ssh' && <>
            <div><label className="block text-xs font-medium text-slate-400 mb-1.5 ml-1">用户名</label><input type="text" value={form.user} onChange={e => setForm({...form, user: e.target.value})} className={ic} /></div>
            <div className="flex gap-1 bg-slate-800 rounded-xl p-1">
              {['password','key','agent'].map(m => (
                <button key={m} type="button" onClick={() => setForm({...form, authMethod: m})}
                  className={`flex-1 py-2 px-3 rounded-lg text-xs font-medium ${form.authMethod===m?'bg-slate-700 text-white':'text-slate-500'}`}>{m==='password'?'密码':m==='key'?'密钥':'Agent'}</button>
              ))}
            </div>
            {form.authMethod==='password' && <div className="relative"><label className="block text-xs font-medium text-slate-400 mb-1.5 ml-1">密码</label><input type={showPw?"text":"password"} value={form.password} onChange={e => setForm({...form, password: e.target.value})} className={ic} /><button type="button" onClick={() => setShowPw(!showPw)} className="absolute right-3 bottom-2.5 text-[10px] text-slate-500 hover:text-slate-300">{showPw?"隐藏":"显示"}</button></div>}
            {form.authMethod==='key' && <>
              <div><label className="block text-xs font-medium text-slate-400 mb-1.5 ml-1">私钥路径</label><input type="text" value={form.keyPath} onChange={e => setForm({...form, keyPath: e.target.value})} className={ic} /></div>
              <div><label className="block text-xs font-medium text-slate-400 mb-1.5 ml-1">密钥内容</label><textarea value={form.keyContent} onChange={e => setForm({...form, keyContent: e.target.value})} rows={3} className={ic+" resize-none"} /></div>
              <div><label className="block text-xs font-medium text-slate-400 mb-1.5 ml-1">密钥密码</label><input type={showPw?"text":"password"} value={form.passphrase} onChange={e => setForm({...form, passphrase: e.target.value})} className={ic} /></div>
            </>}
          </>}

          {/* SS / Trojan */}
          {(form.protocol==='ss'||form.protocol==='trojan') && <>
            <div className="relative"><label className="block text-xs font-medium text-slate-400 mb-1.5 ml-1">密码{form.protocol==='ss'?' / 密钥':''}</label><input type={showPw?"text":"password"} value={form.password} onChange={e => setForm({...form, password: e.target.value})} className={ic} /><button type="button" onClick={() => setShowPw(!showPw)} className="absolute right-3 bottom-2.5 text-[10px] text-slate-500 hover:text-slate-300">{showPw?"隐藏":"显示"}</button></div>
            {form.protocol==='ss' && <div><label className="block text-xs font-medium text-slate-400 mb-1.5 ml-1">加密方式</label><input type="text" value={form.method} onChange={e => setForm({...form, method: e.target.value})} placeholder="aes-256-gcm" className={ic} /></div>}
          </>}

          {/* VMess */}
          {form.protocol==='vmess' && <>
            <div><label className="block text-xs font-medium text-slate-400 mb-1.5 ml-1">UUID</label><input type="text" value={form.password} onChange={e => setForm({...form, password: e.target.value})} className={ic} /></div>
            <div className="grid grid-cols-2 gap-4">
              <div><label className="block text-xs font-medium text-slate-400 mb-1.5 ml-1">传输</label><select value={form.network} onChange={e => setForm({...form, network: e.target.value})} className={ic}><option value="">tcp</option><option value="ws">WebSocket</option><option value="grpc">gRPC</option></select></div>
              <div><label className="block text-xs font-medium text-slate-400 mb-1.5 ml-1">路径</label><input type="text" value={form.path} onChange={e => setForm({...form, path: e.target.value})} placeholder="/ws" className={ic} /></div>
            </div>
            <div className="grid grid-cols-2 gap-4"><div><label className="block text-xs font-medium text-slate-400 mb-1.5 ml-1">Host / SNI</label><input type="text" value={form.hostHeader} onChange={e => setForm({...form, hostHeader: e.target.value})} className={ic} /></div><div className="flex items-center gap-4 pt-6"><label className="flex items-center gap-2 text-sm text-slate-300"><input type="checkbox" checked={form.tls} onChange={e => setForm({...form, tls: e.target.checked})} /> TLS</label></div></div>
          </>}

          {/* HTTP / SOCKS5 */}
          {(form.protocol==='http'||form.protocol==='socks5') && <>
            <div className="grid grid-cols-2 gap-4">
              <div><label className="block text-xs font-medium text-slate-400 mb-1.5 ml-1">用户名</label><input type="text" value={form.user} onChange={e => setForm({...form, user: e.target.value})} className={ic} /></div>
              <div className="relative"><label className="block text-xs font-medium text-slate-400 mb-1.5 ml-1">密码</label><input type={showPw?"text":"password"} value={form.password} onChange={e => setForm({...form, password: e.target.value})} className={ic} /><button type="button" onClick={() => setShowPw(!showPw)} className="absolute right-3 bottom-2.5 text-[10px] text-slate-500 hover:text-slate-300">{showPw?"隐藏":"显示"}</button></div>
            </div>
          </>}
        </div>

        {error && <div className="p-4 bg-red-500/10 text-red-400 border border-red-500/20 rounded-xl text-sm">{error}</div>}

        <div className="flex items-center justify-end gap-3 pt-2">
          <button type="button" onClick={() => onNavigate('nodes')} className="px-4 py-2.5 rounded-xl text-sm text-slate-400 hover:text-white">取消</button>
          <button type="submit" disabled={saving} className="px-5 py-2.5 bg-emerald-500 text-white rounded-xl text-sm font-medium hover:bg-emerald-600 disabled:opacity-50">{saving?'保存中...':'保存节点'}</button>
        </div>
      </form>
    </div>
  )
}
