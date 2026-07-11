import { useState, useEffect } from 'react'
import { Page } from '../types'
import { useServers } from '../hooks/useServers'
import { useWebSocket } from '../hooks/useWebSocket'
import { getToken } from '../api/client'

interface Props { onNavigate: (page: Page, editId?: string, subPage?: string) => void }

export default function Overview({ onNavigate }: Props) {
  const { servers } = useServers()
  const { statuses } = useWebSocket()
  const [update, setUpdate] = useState<{hasUpdate:boolean,latest:string,url:string}|null>(null)
  const [smart, setSmart] = useState({ enabled: false, port: 1080, lanAccess: false })
  const [sysProxy, setSysProxy] = useState(false)
  const [sysLoading, setSysLoading] = useState(true)
  const [toggling, setToggling] = useState<'smart'|'sys'|null>(null)

  useEffect(() => {
    fetch('/api/version/latest').then(r=>r.json()).then(d=>{if(d.hasUpdate)setUpdate(d)}).catch(()=>{})
    fetch('/api/smart/status').then(r => r.json()).then(setSmart).catch(() => {})
    fetch('/api/sysproxy/status').then(r => r.json()).then(d => setSysProxy(d.enabled)).finally(() => setSysLoading(false)).catch(() => setSysLoading(false))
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

  const fmtBytes = (b: number) => b < 1024 ? b + 'B' : b < 1048576 ? (b/1024).toFixed(1)+'KB' : (b/1048576).toFixed(1)+'MB'

  return (
    <div className="animate-slide-up space-y-6">
      <div><h2 className="text-2xl font-bold text-white">总览</h2><p className="text-slate-400 text-sm mt-1">系统代理 · 智能路由</p></div>
      {update && (
        <div className="bg-blue-500/10 border border-blue-500/20 rounded-xl p-3 flex items-center justify-between">
          <span className="text-sm text-blue-400">新版本 v{update.latest} 可用</span>
          <a href={update.url} target="_blank" className="px-3 py-1 bg-blue-500 text-white rounded-lg text-xs">下载</a>
        </div>
      )}

      {/* System Proxy - Clash style */}
      <div className={`rounded-2xl p-5 border-2 transition-all ${sysProxy ? 'bg-emerald-500/5 border-emerald-500/30' : 'bg-slate-900 border-slate-800'}`}>
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-4">
            <div className={`w-10 h-10 rounded-xl flex items-center justify-center text-lg ${sysProxy ? 'bg-emerald-500/20 text-emerald-400' : 'bg-slate-800 text-slate-500'}`}>🌐</div>
            <div>
              <h3 className="text-base font-bold text-white">系统代理</h3>
              <p className={`text-xs mt-0.5 ${sysProxy ? 'text-emerald-400' : 'text-slate-500'}`}>
                {sysLoading ? '检查中...' : sysProxy ? '已开启 · SOCKS5 127.0.0.1:'+(smart.port||1080) : '未开启'}
              </p>
            </div>
          </div>
          <button onClick={toggleSys} disabled={toggling==='sys' || sysLoading}
            className={`relative inline-flex h-8 w-14 items-center rounded-full transition-all ${sysProxy ? 'bg-emerald-500' : 'bg-slate-700'} ${toggling==='sys' ? 'opacity-50' : ''}`}>
            <span className={`inline-block h-6 w-6 rounded-full bg-white shadow-sm transition-transform ${sysProxy ? 'translate-x-7' : 'translate-x-1'}`} />
          </button>
        </div>
      </div>

      {/* Smart Proxy */}
      <div className={`rounded-2xl p-5 border-2 transition-all ${smart.enabled ? 'bg-blue-500/5 border-blue-500/20' : 'bg-slate-900 border-slate-800'}`}>
        <div className="flex items-center justify-between mb-4">
          <div className="flex items-center gap-4">
            <div className={`w-10 h-10 rounded-xl flex items-center justify-center text-lg ${smart.enabled ? 'bg-blue-500/20 text-blue-400' : 'bg-slate-800 text-slate-500'}`}>🧠</div>
            <div>
              <h3 className="text-base font-bold text-white">智能代理</h3>
              <p className="text-xs text-slate-500 mt-0.5">
                {smart.enabled ? <>端口 :<code className="text-blue-400 ml-1">{smart.port}</code> · 节点池 {servers.length}</> : '已停止'}
              </p>
            </div>
          </div>
          <button onClick={toggleSmart} disabled={toggling==='smart'}
            className={`relative inline-flex h-8 w-14 items-center rounded-full transition-all ${smart.enabled ? 'bg-blue-500' : 'bg-slate-700'} ${toggling==='smart' ? 'opacity-50' : ''}`}>
            <span className={`inline-block h-6 w-6 rounded-full bg-white shadow-sm transition-transform ${smart.enabled ? 'translate-x-7' : 'translate-x-1'}`} />
          </button>
        </div>
        {smart.enabled && (
          <div className="grid grid-cols-4 gap-3 pt-4 border-t border-slate-800">
            {[{l:'下载',v:fmtBytes(totalIn),c:'text-blue-400'},{l:'上传',v:fmtBytes(totalOut),c:'text-emerald-400'},{l:'连接',v:activeConns,c:'text-white'},{l:'节点',v:servers.length,c:'text-white'}]
              .map(s => <div key={s.l} className="text-center p-2 bg-slate-800/30 rounded-xl"><div className={`text-lg font-bold font-mono ${s.c}`}>{s.v}</div><div className="text-[10px] text-slate-500 mt-0.5">{s.l}</div></div>)}
          </div>
        )}
      </div>

      {/* Node cards */}
      <div className="grid grid-cols-2 gap-4">
        <div onClick={() => onNavigate('nodes')} className="bg-slate-900 border border-slate-800 rounded-2xl p-5 hover:border-slate-700/50 cursor-pointer transition-colors">
          <div className="flex items-center justify-between mb-2"><h3 className="text-sm font-semibold text-white">SSH 节点</h3><span className="text-2xl font-bold text-white">{sshServers.length}</span></div>
          <p className="text-xs text-slate-500">独立代理 / 参与智能路由</p>
        </div>
        <div onClick={() => onNavigate('nodes')} className="bg-slate-900 border border-slate-800 rounded-2xl p-5 hover:border-slate-700/50 cursor-pointer transition-colors">
          <div className="flex items-center justify-between mb-2"><h3 className="text-sm font-semibold text-white">代理节点</h3><span className="text-2xl font-bold text-white">{proxyServers.length}</span></div>
          <p className="text-xs text-slate-500">SS / VMess / Trojan 等</p>
        </div>
      </div>
    </div>
  )
}
