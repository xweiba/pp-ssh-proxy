import { useState, useEffect, useRef } from 'react'
import { Page } from '../types'
import { useTranslation } from '../i18n/useTranslation'
import { authApi, systemApi, clearToken } from '../api/client'

interface SettingsProps { onNavigate: (page: Page) => void; onLogout: () => void }

export default function Settings({ onLogout }: SettingsProps) {
  const { tr } = useTranslation()
  const [oldPass, setOldPass] = useState('')
  const [newPass, setNewPass] = useState('')
  const [pwMsg, setPwMsg] = useState<{ok:boolean;text:string}|null>(null)
  const [pwSaving, setPwSaving] = useState(false)
  const [autoStart, setAutoStart] = useState(false)
  const [autoStartLoading, setAutoStartLoading] = useState(true)
  const [platform, setPlatform] = useState('')
  const [webPort, setWebPort] = useState(8080)
  const [portMsg, setPortMsg] = useState<string|null>(null)
  const [authEnabled, setAuthEnabled] = useState(true)
  const [browserOpen, setBrowserOpen] = useState(true)
  const [browserLoading, setBrowserLoading] = useState(true)
  const [restarting, setRestarting] = useState(false)
  const [restartCountdown, setRestartCountdown] = useState(0)
  const [restartDone, setRestartDone] = useState(false)
  const pollRef = useRef<ReturnType<typeof setInterval>|undefined>(undefined)
  const [exportPass, setExportPass] = useState('')
  const [importPass, setImportPass] = useState('')
  const [importMsg, setImportMsg] = useState<{ok:boolean;text:string}|null>(null)
  const [importing, setImporting] = useState(false)
  const fileRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    systemApi.getAutoStart().then(r => { setAutoStart(r.enabled); setPlatform(r.platform) }).finally(() => setAutoStartLoading(false))
    systemApi.getVersion().then(r => setWebPort(r.webPort)).catch(() => {})
    fetch('/api/auth/status').then(r => r.json()).then(d => setAuthEnabled(d.authEnabled)).catch(() => {})
    fetch('/api/browser/status').then(r => r.json()).then(d => setBrowserOpen(d.browserOpen)).finally(() => setBrowserLoading(false)).catch(() => setBrowserLoading(false))
    return () => { if (pollRef.current) clearInterval(pollRef.current) }
  }, [])

  const handleChangePassword = async () => {
    if (!oldPass || !newPass) return; setPwSaving(true); setPwMsg(null)
    try { const r = await authApi.changePassword(oldPass, newPass); setPwMsg({ok:true,text:r.message||'已更新'}); setOldPass(''); setNewPass('') }
    catch (err) { setPwMsg({ok:false,text:err instanceof Error?err.message:'失败'}) } finally { setPwSaving(false) }
  }
  const handleToggleAutoStart = async (enabled: boolean) => { setAutoStart(enabled); try { setAutoStart((await systemApi.setAutoStart(enabled)).enabled) } catch { setAutoStart(!enabled) } }
  const handleSetPort = async () => { try { setPortMsg((await systemApi.setPort(webPort)).message) } catch (err) { setPortMsg(err instanceof Error?err.message:'失败') } }
  const handleToggleBrowser = async (enabled: boolean) => { setBrowserOpen(enabled)
    try { await fetch('/api/browser/toggle', { method: 'POST', headers: { 'Content-Type': 'application/json', Authorization: 'Bearer ' + localStorage.getItem('ssh_proxy_token') }, body: JSON.stringify({ enabled }) }) } catch { setBrowserOpen(!enabled) }
  }

  const handleToggleAuth = async (enabled: boolean) => { setAuthEnabled(enabled); try { await fetch('/api/auth/toggle', { method: 'POST', headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${localStorage.getItem('ssh_proxy_token')}` }, body: JSON.stringify({ enabled }) }) } catch { setAuthEnabled(!enabled) } }

  const handleRestart = async () => {
    setRestarting(true); setRestartCountdown(0); setRestartDone(false)
    try { await systemApi.restart() } catch {}
    let count = 0
    pollRef.current = setInterval(async () => { count++; setRestartCountdown(count)
      try { const res = await fetch('/api/auth/check'); if (res.ok) { clearInterval(pollRef.current); setRestartDone(true); setTimeout(() => { clearToken(); window.location.reload() }, 1500) } } catch {}
    }, 2000)
  }

  const handleReset = async () => {
    if (!confirm('确定要重置所有配置吗？这将清除所有数据。')) return
    try { await fetch('/api/system/reset', { method: 'POST', headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${localStorage.getItem('ssh_proxy_token')}` } }) } catch {}
    setRestarting(true); setRestartDone(false); setRestartCountdown(0)
    let count = 0
    pollRef.current = setInterval(async () => { count++; setRestartCountdown(count)
      try { const res = await fetch('/api/auth/check'); if (res.ok) { clearInterval(pollRef.current); setRestartDone(true); setTimeout(() => { clearToken(); window.location.reload() }, 1500) } } catch {}
    }, 2000)
  }

  const handleExport = async (encrypted: boolean) => { try { await systemApi.exportConfig(encrypted ? exportPass || 'default' : undefined) } catch (err) { alert(err instanceof Error ? err.message : '失败') } }
  const handleImport = async () => {
    const file = fileRef.current?.files?.[0]; if (!file) return; setImporting(true); setImportMsg(null)
    try { const r = await systemApi.importConfig(file, importPass || undefined); setImportMsg({ok:true,text:`${r.servers}服务器,${r.proxies}代理`}); setImportPass(''); if (fileRef.current) fileRef.current.value = '' }
    catch (err) { setImportMsg({ok:false,text:err instanceof Error?err.message:'失败'}) } finally { setImporting(false) }
  }

  if (restarting) {
    return <div className="fixed inset-0 z-50 bg-slate-950 flex items-center justify-center"><div className="text-center">
      {!restartDone ? <><div className="relative w-20 h-20 mx-auto mb-6"><div className="absolute inset-0 rounded-full border-2 border-slate-800" /><div className="absolute inset-0 rounded-full border-2 border-transparent border-t-emerald-400 animate-spin" /><div className="absolute inset-2 rounded-full border-2 border-transparent border-t-emerald-500/60 animate-spin" style={{animationDuration:'1.5s',animationDirection:'reverse'}} /><div className="absolute inset-0 flex items-center justify-center"><svg className="w-8 h-8 text-emerald-400 animate-pulse" fill="none" viewBox="0 0 24 24" stroke="currentColor"><path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M7.5 21L3 16.5m0 0L7.5 12M3 16.5h13.5m0-13.5L21 7.5m0 0L16.5 12M21 7.5H7.5" /></svg></div></div><h2 className="text-lg font-bold text-white mb-2">服务重启中...</h2><p className="text-xs text-slate-600 font-mono">已等待 {restartCountdown*2} 秒...</p></>
      : <><div className="w-20 h-20 mx-auto mb-6 rounded-full bg-emerald-500/10 border border-emerald-500/30 flex items-center justify-center"><svg className="w-10 h-10 text-emerald-400" fill="none" viewBox="0 0 24 24" stroke="currentColor"><path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M4.5 12.75l6 6 9-13.5" /></svg></div><h2 className="text-lg font-bold text-white mb-2">重启完成！</h2></>}
    </div></div>
  }

  const ic = "px-3.5 py-2.5 bg-slate-800/70 border border-slate-700 rounded-xl text-sm text-white placeholder:text-slate-500 focus:outline-none focus:ring-2 focus:ring-emerald-500/30 transition-all"

  return (
    <div className="max-w-2xl animate-slide-up">
      <h2 className="text-2xl font-bold text-white tracking-tight mb-1">设置</h2>
      <p className="text-slate-400 text-sm mb-8">应用偏好与安全设置</p>

      <div className="space-y-6">
        {/* Password protect toggle */}
        <div className="bg-slate-900 border border-slate-800 rounded-2xl p-6 space-y-4">
          <h3 className="text-xs font-semibold text-slate-400 uppercase tracking-wider">密码保护</h3>
          <div className="flex items-center justify-between">
            <div><p className="text-sm text-white">启用密码登录</p><p className="text-xs text-slate-500 mt-0.5">关闭后无需密码即可访问管理界面</p></div>
            <button onClick={() => handleToggleAuth(!authEnabled)} className={`relative inline-flex h-7 w-12 items-center rounded-full transition-all ${authEnabled?'bg-emerald-500':'bg-slate-700'}`}><span className={`inline-block h-5 w-5 rounded-full bg-white transition-transform ${authEnabled?'translate-x-6':'translate-x-0.5'}`} /></button>
          </div>
          {!authEnabled && <p className="text-[11px] text-amber-400/70">⚠ 任何人可以访问管理界面，建议仅本地使用时关闭</p>}
          {authEnabled && <div className="pt-2 border-t border-slate-800"><button onClick={onLogout} className="px-4 py-2.5 rounded-xl text-sm font-medium text-slate-500 hover:text-red-400 hover:bg-slate-900 border border-slate-800 transition-colors">{tr('settings.logout')}</button></div>}
        </div>

        {/* Change password */}
        <div className="bg-slate-900 border border-slate-800 rounded-2xl p-6 space-y-4">
          <h3 className="text-xs font-semibold text-slate-400 uppercase tracking-wider">修改密码</h3>
          <div className="grid grid-cols-2 gap-3">
            <div><label className="block text-xs font-medium text-slate-400 mb-1.5 ml-1">当前密码</label><input type="password" value={oldPass} onChange={e => setOldPass(e.target.value)} placeholder="输入当前密码" className={`w-full ${ic}`} /></div>
            <div><label className="block text-xs font-medium text-slate-400 mb-1.5 ml-1">新密码</label><input type="password" value={newPass} onChange={e => setNewPass(e.target.value)} placeholder="输入新密码" className={`w-full ${ic}`} /></div>
          </div>
          {pwMsg && <div className={`p-3 rounded-xl text-sm font-medium ${pwMsg.ok?'bg-emerald-500/10 text-emerald-400 border border-emerald-500/20':'bg-red-500/10 text-red-400 border border-red-500/20'}`}>{pwMsg.text}</div>}
          <button onClick={handleChangePassword} disabled={pwSaving||!oldPass||!newPass} className="px-4 py-2.5 bg-slate-800 text-white rounded-xl text-sm font-medium hover:bg-slate-700 border border-slate-700 transition-colors disabled:opacity-40">{pwSaving?'保存中...':'更新密码'}</button>
          <div className="pt-2 border-t border-slate-800"><p className="text-[11px] text-slate-600 leading-relaxed">忘记密码？删除 <code className="text-slate-400 bg-slate-700/50 px-1.5 py-0.5 rounded font-mono">~/.ssh-proxy/password</code> 文件，重启服务后密码恢复为默认 <code className="text-slate-400 bg-slate-700/50 px-1.5 py-0.5 rounded font-mono">admin</code></p></div>
        </div>

        {/* Web UI port */}
        <div className="bg-slate-900 border border-slate-800 rounded-2xl p-6 space-y-4">
          <h3 className="text-xs font-semibold text-slate-400 uppercase tracking-wider">管理端口</h3>
          <div className="flex items-center gap-3"><input type="number" value={webPort} onChange={e => setWebPort(parseInt(e.target.value)||8080)} className={`w-32 ${ic} font-mono`} /><button onClick={handleSetPort} className="px-4 py-2.5 bg-slate-800 text-white rounded-xl text-sm font-medium hover:bg-slate-700 border border-slate-700">修改端口</button></div>
          {portMsg && <p className="text-xs text-amber-400">{portMsg}</p>}
          <p className="text-xs text-slate-600">修改后需重启服务生效</p>
        </div>

        {/* Browser */}
        <div className="bg-slate-900 border border-slate-800 rounded-2xl p-6 space-y-4">
          <h3 className="text-xs font-semibold text-slate-400 uppercase tracking-wider">启动时打开浏览器</h3>
          <div className="flex items-center justify-between">
            <div><p className="text-sm text-white">自动弹出浏览器</p><p className="text-xs text-slate-500 mt-0.5">启动服务时自动打开管理页面</p></div>
            {browserLoading ? <span className="text-xs text-slate-600">...</span> :
              <button onClick={() => handleToggleBrowser(!browserOpen)} className={`relative inline-flex h-7 w-12 rounded-full ${browserOpen?'bg-emerald-500':'bg-slate-700'}`}><span className={`inline-block h-5 w-5 rounded-full bg-white transition-transform ${browserOpen?'translate-x-6':'translate-x-0.5'}`} /></button>}
          </div>
        </div>

        {/* Auto start */}
        <div className="bg-slate-900 border border-slate-800 rounded-2xl p-6 space-y-4">
          <h3 className="text-xs font-semibold text-slate-400 uppercase tracking-wider">开机自启</h3>
          <div className="flex items-center justify-between">
            <div><p className="text-sm text-white">系统启动时自动运行</p><p className="text-xs text-slate-500 mt-0.5">{platform==='darwin'?'macOS LaunchAgent':platform==='linux'?'Linux systemd':platform==='windows'?'Windows Registry':'当前平台'}</p></div>
            {autoStartLoading ? <span className="text-xs text-slate-600">检查中...</span> :
              <button onClick={() => handleToggleAutoStart(!autoStart)} className={`relative inline-flex h-7 w-12 rounded-full ${autoStart?'bg-emerald-500':'bg-slate-700'}`}><span className={`inline-block h-5 w-5 rounded-full bg-white transition-transform ${autoStart?'translate-x-6':'translate-x-0.5'}`} /></button>}
          </div>
        </div>

        {/* Import/Export */}
        <div className="bg-slate-900 border border-slate-800 rounded-2xl p-6 space-y-4">
          <h3 className="text-xs font-semibold text-slate-400 uppercase tracking-wider">导入 / 导出</h3>
          <div className="space-y-3"><p className="text-sm text-white font-medium">导出配置</p>
            <div className="flex items-center gap-3"><input type="password" value={exportPass} onChange={e => setExportPass(e.target.value)} placeholder="加密密码（留空不加密）" className={`flex-1 ${ic}`} /></div>
            <div className="flex gap-2"><button onClick={() => handleExport(false)} className="px-3 py-2 bg-slate-800 text-slate-300 rounded-lg text-xs font-medium hover:bg-slate-700 border border-slate-700">导出明文</button><button onClick={() => handleExport(true)} className="px-3 py-2 bg-slate-800 text-amber-400 rounded-lg text-xs font-medium hover:bg-amber-500/10 border border-amber-500/20">加密导出</button></div>
          </div>
          <div className="space-y-3 pt-4 border-t border-slate-800"><p className="text-sm text-white font-medium">导入配置</p>
            <div className="flex items-center gap-3"><input type="password" value={importPass} onChange={e => setImportPass(e.target.value)} placeholder="解密密码（未加密留空）" className={`flex-1 ${ic}`} /></div>
            <div className="flex items-center gap-2"><input ref={fileRef} type="file" accept=".json,.enc" className="flex-1 text-xs text-slate-400 file:mr-3 file:py-2 file:px-3 file:rounded-lg file:text-xs file:font-medium file:bg-slate-800 file:text-slate-300 file:border file:border-slate-700" /><button onClick={handleImport} disabled={importing} className="px-4 py-2 bg-slate-800 text-slate-300 rounded-lg text-xs font-medium hover:bg-slate-700 border border-slate-700 disabled:opacity-40">{importing?'导入中...':'导入'}</button></div>
            {importMsg && <div className={`p-2.5 rounded-lg text-xs font-medium ${importMsg.ok?'bg-emerald-500/10 text-emerald-400':'bg-red-500/10 text-red-400'}`}>{importMsg.text}</div>}
          </div>
        </div>

        {/* System */}
        <div className="bg-slate-900 border border-slate-800 rounded-2xl p-6 space-y-4">
          <h3 className="text-xs font-semibold text-slate-400 uppercase tracking-wider">系统操作</h3>
          <div className="flex items-center justify-between"><p className="text-sm text-white">重启服务</p><div className="flex gap-2">
            <button onClick={handleRestart} className="px-4 py-2 rounded-xl text-sm font-medium bg-amber-500/10 text-amber-400 border border-amber-500/20 hover:bg-amber-500/20 flex items-center gap-2"><svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor"><path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M16.023 9.348h4.992v-.001M2.985 19.644v-4.992m0 0h4.992m-4.993 0l3.181 3.183a8.25 8.25 0 0013.803-3.7M4.031 9.865a8.25 8.25 0 0113.803-3.7l3.181 3.182" /></svg>重启</button>
            <button onClick={handleReset} className="px-4 py-2 rounded-xl text-sm font-medium bg-red-500/10 text-red-400 border border-red-500/20 hover:bg-red-500/20 flex items-center gap-2">重置配置</button>
          </div></div>
        </div>

        <div className="space-y-3 text-sm text-slate-500">
          <div className="flex justify-between"><span>版本</span><span className="text-slate-300 font-mono">1.0.0</span></div>
          <div className="flex justify-between"><span>配置目录</span><code className="text-slate-300 text-xs">~/.ssh-proxy/</code></div>
        </div>
      </div>
    </div>
  )
}
