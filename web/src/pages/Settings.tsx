import { useState, useEffect, useRef } from 'react'
import { Page } from '../types'
import { useTranslation } from '../i18n/useTranslation'
import { authApi, systemApi, clearToken } from '../api/client'

interface SettingsProps {
  onNavigate: (page: Page) => void
  onLogout: () => void
}

export default function Settings({ onLogout }: SettingsProps) {
  const { tr } = useTranslation()
  const [oldPass, setOldPass] = useState('')
  const [newPass, setNewPass] = useState('')
  const [pwMsg, setPwMsg] = useState<{ ok: boolean; text: string } | null>(null)
  const [pwSaving, setPwSaving] = useState(false)

  const [autoStart, setAutoStart] = useState(false)
  const [autoStartLoading, setAutoStartLoading] = useState(true)
  const [platform, setPlatform] = useState('')

  const [restarting, setRestarting] = useState(false)
  const [restartCountdown, setRestartCountdown] = useState(0)
  const [restartDone, setRestartDone] = useState(false)
  const pollRef = useRef<ReturnType<typeof setInterval> | null>(null)

  // Import/export
  const [exportPass, setExportPass] = useState('')
  const [importPass, setImportPass] = useState('')
  const [importMsg, setImportMsg] = useState<{ ok: boolean; text: string } | null>(null)
  const [importing, setImporting] = useState(false)
  const fileRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    systemApi.getAutoStart().then((r) => {
      setAutoStart(r.enabled)
      setPlatform(r.platform)
    }).finally(() => setAutoStartLoading(false))
  }, [])

  useEffect(() => {
    return () => { if (pollRef.current) clearInterval(pollRef.current) }
  }, [])

  const handleChangePassword = async () => {
    if (!oldPass || !newPass) return
    setPwSaving(true)
    setPwMsg(null)
    try {
      const r = await authApi.changePassword(oldPass, newPass)
      setPwMsg({ ok: true, text: r.message || tr('password.updated') })
      setOldPass('')
      setNewPass('')
    } catch (err) {
      setPwMsg({ ok: false, text: err instanceof Error ? err.message : tr('save.fail') })
    } finally { setPwSaving(false) }
  }

  const handleToggleAutoStart = async (enabled: boolean) => {
    setAutoStart(enabled)
    try {
      const r = await systemApi.setAutoStart(enabled)
      setAutoStart(r.enabled)
    } catch { setAutoStart(!enabled) }
  }

  const handleExport = async (encrypted: boolean) => {
    try {
      await systemApi.exportConfig(encrypted ? (exportPass || 'default') : undefined)
    } catch (err) {
      alert(err instanceof Error ? err.message : tr('export.fail'))
    }
  }

  const handleImport = async () => {
    const file = fileRef.current?.files?.[0]
    if (!file) return
    setImporting(true)
    setImportMsg(null)
    try {
      const r = await systemApi.importConfig(file, importPass || undefined)
      setImportMsg({ ok: true, text: tr('import.success', { servers: r.servers, proxies: r.proxies }) })
      setImportPass('')
      if (fileRef.current) fileRef.current.value = ''
    } catch (err) {
      setImportMsg({ ok: false, text: err instanceof Error ? err.message : tr('import.fail') })
    } finally { setImporting(false) }
  }

  const handleRestart = async () => {
    setRestarting(true)
    setRestartCountdown(0)
    setRestartDone(false)
    try { await systemApi.restart() } catch {}
    let count = 0
    pollRef.current = setInterval(async () => {
      count++; setRestartCountdown(count)
      try {
        const res = await fetch('/api/auth/check')
        if (res.ok) {
          if (pollRef.current) clearInterval(pollRef.current)
          setRestartDone(true)
          setTimeout(() => { clearToken(); window.location.reload() }, 1500)
        }
      } catch {}
    }, 2000)
  }

  if (restarting) {
    return (
      <div className="fixed inset-0 z-50 bg-slate-950 flex items-center justify-center">
        <div className="text-center">
          {!restartDone ? (
            <>
              <div className="relative w-20 h-20 mx-auto mb-6">
                <div className="absolute inset-0 rounded-full border-2 border-slate-800" />
                <div className="absolute inset-0 rounded-full border-2 border-transparent border-t-emerald-400 animate-spin" />
                <div className="absolute inset-2 rounded-full border-2 border-transparent border-t-emerald-500/60 animate-spin" style={{ animationDuration: '1.5s', animationDirection: 'reverse' }} />
                <div className="absolute inset-0 flex items-center justify-center">
                  <svg className="w-8 h-8 text-emerald-400 animate-pulse" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                    <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M7.5 21L3 16.5m0 0L7.5 12M3 16.5h13.5m0-13.5L21 7.5m0 0L16.5 12M21 7.5H7.5" />
                  </svg>
                </div>
              </div>
              <h2 className="text-lg font-bold text-white mb-2">{tr('settings.restarting')}</h2>
              <p className="text-sm text-slate-500 mb-1">{tr('settings.restartWait')}</p>
              <p className="text-xs text-slate-600 font-mono">{tr('settings.restartWait')} ({restartCountdown * 2}s)<span className="animate-pulse">...</span></p>
            </>
          ) : (
            <>
              <div className="w-20 h-20 mx-auto mb-6 rounded-full bg-emerald-500/10 border border-emerald-500/30 flex items-center justify-center">
                <svg className="w-10 h-10 text-emerald-400" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                  <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M4.5 12.75l6 6 9-13.5" />
                </svg>
              </div>
              <h2 className="text-lg font-bold text-white mb-2">{tr('settings.restartDone')}</h2>
              <p className="text-sm text-slate-400">{tr('settings.restartRedirect')}</p>
            </>
          )}
        </div>
      </div>
    )
  }

  return (
    <div className="max-w-2xl animate-slide-up">
      <h2 className="text-2xl font-bold text-white tracking-tight mb-1">{tr('settings.title')}</h2>
      <p className="text-slate-400 text-sm mb-8">{tr('settings.subtitle')}</p>

      <div className="space-y-6">
        {/* 修改密码 */}
        <div className="bg-slate-900 border border-slate-800 rounded-2xl p-6 space-y-4">
          <h3 className="text-xs font-semibold text-slate-400 uppercase tracking-wider">{tr('settings.changePassword')}</h3>

          <div className="grid grid-cols-2 gap-3">
            <div>
              <label className="block text-xs font-medium text-slate-400 mb-1.5 ml-1">{tr('settings.oldPass')}</label>
              <input type="password" value={oldPass} onChange={(e) => setOldPass(e.target.value)} placeholder={tr('settings.oldPass')}
                className="w-full px-3.5 py-2.5 bg-slate-800/70 border border-slate-700 rounded-xl text-sm text-white placeholder:text-slate-500 focus:outline-none focus:ring-2 focus:ring-emerald-500/30 focus:border-emerald-500/50 transition-all" />
            </div>
            <div>
              <label className="block text-xs font-medium text-slate-400 mb-1.5 ml-1">{tr('settings.newPass')}</label>
              <input type="password" value={newPass} onChange={(e) => setNewPass(e.target.value)} placeholder={tr('settings.newPass')}
                className="w-full px-3.5 py-2.5 bg-slate-800/70 border border-slate-700 rounded-xl text-sm text-white placeholder:text-slate-500 focus:outline-none focus:ring-2 focus:ring-emerald-500/30 focus:border-emerald-500/50 transition-all" />
            </div>
          </div>

          {pwMsg && (
            <div className={`p-3 rounded-xl text-sm font-medium ${pwMsg.ok ? 'bg-emerald-500/10 text-emerald-400 border border-emerald-500/20' : 'bg-red-500/10 text-red-400 border border-red-500/20'}`}>
              {pwMsg.text}
            </div>
          )}

          <button onClick={handleChangePassword} disabled={pwSaving || !oldPass || !newPass}
            className="px-4 py-2.5 bg-slate-800 text-white rounded-xl text-sm font-medium hover:bg-slate-700 border border-slate-700 transition-colors disabled:opacity-40">
            {pwSaving ? tr('settings.saving') : tr('settings.updatePass')}
          </button>

          <div className="pt-2 border-t border-slate-800">
            <p className="text-[11px] text-slate-600 leading-relaxed">
              {tr('settings.passwordReset')}
            </p>
          </div>
        </div>

        {/* 开机自启 */}
        <div className="bg-slate-900 border border-slate-800 rounded-2xl p-6 space-y-4">
          <h3 className="text-xs font-semibold text-slate-400 uppercase tracking-wider">{tr('settings.autoStart')}</h3>
          <div className="flex items-center justify-between">
            <div>
              <p className="text-sm text-white">{tr('settings.autoStartDesc')}</p>
              <p className="text-xs text-slate-500 mt-0.5">
                {platform === 'darwin' ? 'macOS LaunchAgent' : platform === 'linux' ? 'Linux systemd 用户服务' : platform === 'windows' ? 'Windows 注册表启动项' : '当前平台'}
              </p>
            </div>
            {autoStartLoading ? (
              <span className="text-xs text-slate-600">{tr('settings.autoStartCheck')}</span>
            ) : (
              <button onClick={() => handleToggleAutoStart(!autoStart)}
                className={`relative inline-flex h-7 w-12 items-center rounded-full transition-all duration-200 ${autoStart ? 'bg-emerald-500' : 'bg-slate-700'}`}>
                <span className={`inline-block h-5 w-5 transform rounded-full bg-white shadow-sm transition-transform duration-200 ${autoStart ? 'translate-x-6' : 'translate-x-0.5'}`} />
              </button>
            )}
          </div>
        </div>

        {/* 代理自启 */}
        <div className="bg-slate-900 border border-slate-800 rounded-2xl p-6 space-y-4">
          <h3 className="text-xs font-semibold text-slate-400 uppercase tracking-wider">{tr('settings.proxyAutoStart')}</h3>
          <p className="text-xs text-slate-500">{tr('settings.proxyAutoStartDesc')}</p>
        </div>

        {/* 重启 */}
        <div className="bg-slate-900 border border-slate-800 rounded-2xl p-6 space-y-4">
          <h3 className="text-xs font-semibold text-slate-400 uppercase tracking-wider">{tr('settings.restart')}</h3>
          <div className="flex items-center justify-between">
            <p className="text-sm text-white">{tr('settings.restartBtn')}</p>
            <button onClick={handleRestart}
              className="px-4 py-2 rounded-xl text-sm font-medium bg-amber-500/10 text-amber-400 border border-amber-500/20 hover:bg-amber-500/20 transition-colors flex items-center gap-2">
              <svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor"><path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M16.023 9.348h4.992v-.001M2.985 19.644v-4.992m0 0h4.992m-4.993 0l3.181 3.183a8.25 8.25 0 0013.803-3.7M4.031 9.865a8.25 8.25 0 0113.803-3.7l3.181 3.182" /></svg>
              {tr('settings.restartBtn')}
            </button>
          </div>
        </div>

        {/* 导入导出 */}
        <div className="bg-slate-900 border border-slate-800 rounded-2xl p-6 space-y-4">
          <h3 className="text-xs font-semibold text-slate-400 uppercase tracking-wider">{tr('settings.importExport')}</h3>

          {/* Export */}
          <div className="space-y-3">
            <p className="text-sm text-white font-medium">{tr('settings.exportTitle')}</p>
            <div className="flex items-center gap-3">
              <input type="password" value={exportPass} onChange={(e) => setExportPass(e.target.value)}
                placeholder={tr('settings.exportPass')}
                className="flex-1 px-3 py-2 bg-slate-800/70 border border-slate-700 rounded-lg text-sm text-white placeholder:text-slate-500 focus:outline-none focus:ring-2 focus:ring-emerald-500/30" />
            </div>
            <div className="flex gap-2">
              <button onClick={() => handleExport(false)}
                className="px-3 py-2 bg-slate-800 text-slate-300 rounded-lg text-xs font-medium hover:bg-slate-700 border border-slate-700 transition-colors">
                {tr('settings.exportPlain')}
              </button>
              <button onClick={() => handleExport(true)}
                className="px-3 py-2 bg-slate-800 text-amber-400 rounded-lg text-xs font-medium hover:bg-amber-500/10 border border-amber-500/20 transition-colors">
                {tr('settings.exportEnc')}
              </button>
            </div>
          </div>

          {/* Import */}
          <div className="space-y-3 pt-4 border-t border-slate-800">
            <p className="text-sm text-white font-medium">{tr('settings.importTitle')}</p>
            <div className="flex items-center gap-3">
              <input type="password" value={importPass} onChange={(e) => setImportPass(e.target.value)}
                placeholder={tr('settings.importPass')}
                className="flex-1 px-3 py-2 bg-slate-800/70 border border-slate-700 rounded-lg text-sm text-white placeholder:text-slate-500 focus:outline-none focus:ring-2 focus:ring-emerald-500/30" />
            </div>
            <div className="flex items-center gap-2">
              <input ref={fileRef} type="file" accept=".json,.enc"
                className="flex-1 text-xs text-slate-400 file:mr-3 file:py-2 file:px-3 file:rounded-lg file:text-xs file:font-medium file:bg-slate-800 file:text-slate-300 file:border file:border-slate-700 hover:file:bg-slate-700" />
              <button onClick={handleImport} disabled={importing}
                className="px-4 py-2 bg-slate-800 text-slate-300 rounded-lg text-xs font-medium hover:bg-slate-700 border border-slate-700 transition-colors disabled:opacity-40 whitespace-nowrap">
                {importing ? tr('settings.importing') : tr('settings.importBtn')}
              </button>
            </div>
            {importMsg && (
              <div className={`p-2.5 rounded-lg text-xs font-medium ${importMsg.ok ? 'bg-emerald-500/10 text-emerald-400 border border-emerald-500/20' : 'bg-red-500/10 text-red-400 border border-red-500/20'}`}>
                {importMsg.text}
              </div>
            )}
          </div>
        </div>

        {/* 关于 */}
        <div className="bg-slate-900 border border-slate-800 rounded-2xl p-6 space-y-4">
          <h3 className="text-xs font-semibold text-slate-400 uppercase tracking-wider">{tr('settings.about')}</h3>
          <div className="space-y-3 text-sm">
            <div className="flex justify-between"><span className="text-slate-500">{tr('settings.version')}</span><span className="text-slate-300 font-mono">1.0.0</span></div>
            <div className="flex justify-between border-t border-slate-800/50 pt-3"><span className="text-slate-500">{tr('settings.configDir')}</span><code className="text-slate-300 text-xs">~/.ssh-proxy/</code></div>
            <div className="flex justify-between border-t border-slate-800/50 pt-3"><span className="text-slate-500">{tr('settings.protocol')}</span><span className="text-slate-300 font-mono text-xs">SOCKS5 / SOCKS4 / HTTP</span></div>
          </div>
        </div>

        <div className="pt-2">
          <button onClick={onLogout}
            className="px-4 py-2.5 rounded-xl text-sm font-medium text-slate-500 hover:text-red-400 hover:bg-slate-900 border border-slate-800 transition-colors">
            {tr('settings.logout')}
          </button>
        </div>
      </div>
    </div>
  )
}
