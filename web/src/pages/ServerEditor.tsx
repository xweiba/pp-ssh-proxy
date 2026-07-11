import { useState, useEffect } from 'react'
import { Page } from '../types'
import { useTranslation } from '../i18n/useTranslation'
import { serversApi } from '../api/client'
import { useServers } from '../hooks/useServers'

interface ServerEditorProps {
  serverId?: string
  onNavigate: (page: Page) => void
}

const emptyServer = {
  name: '',
  host: '',
  port: 22,
  user: 'root',
  authMethod: 'password' as 'password' | 'key' | 'agent',
  password: '',
  keyPath: '',
  keyContent: '',
  passphrase: '',
  strictHostKey: false,
}

export default function ServerEditor({ serverId, onNavigate }: ServerEditorProps) {
  const { tr } = useTranslation()
  const { servers, refetch } = useServers()
  const [form, setForm] = useState(emptyServer)
  const [saving, setSaving] = useState(false)
  const [testResult, setTestResult] = useState<{ ok: boolean; msg: string } | null>(null)
  const [testing, setTesting] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const isEdit = !!serverId

  useEffect(() => {
    if (serverId && servers.length > 0) {
      const existing = servers.find((s) => s.id === serverId)
      if (existing) {
        setForm({
          name: existing.name,
          host: existing.host,
          port: existing.port,
          user: existing.user,
          authMethod: existing.authMethod,
          password: existing.password || '',
          keyPath: existing.keyPath || '',
          keyContent: existing.keyContent || '',
          passphrase: existing.passphrase || '',
          strictHostKey: existing.strictHostKey,
        })
      }
    }
  }, [serverId, servers])

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setError(null)
    setSaving(true)
    try {
      if (isEdit && serverId) {
        await serversApi.update(serverId, form)
      } else {
        await serversApi.create(form)
      }
      await refetch()
      onNavigate('servers')
    } catch (err) {
      setError(err instanceof Error ? err.message : tr('save.fail'))
    } finally {
      setSaving(false)
    }
  }

  const handleTest = async () => {
    if (!serverId) return
    setTesting(true)
    setTestResult(null)
    try {
      await serversApi.update(serverId, form)
      const result = await serversApi.test(serverId)
      setTestResult({ ok: result.success, msg: result.success ? tr('serverEditor.connSuccess') : (result.error || tr('serverEditor.connFail')) })
    } catch (err) {
      setTestResult({ ok: false, msg: err instanceof Error ? err.message : tr('save.fail') })
    } finally {
      setTesting(false)
    }
  }

  const inputClass = "w-full px-3.5 py-2.5 bg-slate-800/70 border border-slate-700 rounded-xl text-sm text-white placeholder:text-slate-500 focus:outline-none focus:ring-2 focus:ring-emerald-500/30 focus:border-emerald-500/50 transition-all font-mono"

  return (
    <div className="max-w-2xl animate-slide-up">
      <div className="flex items-center gap-4 mb-8">
        <button
          onClick={() => onNavigate('servers')}
          className="p-2 rounded-lg text-slate-500 hover:text-slate-300 hover:bg-slate-800 transition-colors"
        >
          <svg className="w-5 h-5" fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={1.5} d="M10.5 19.5L3 12m0 0l7.5-7.5M3 12h18" />
          </svg>
        </button>
        <div>
          <h2 className="text-2xl font-bold text-white tracking-tight">{isEdit ? tr('serverEditor.edit') : tr('serverEditor.add')}</h2>
          <p className="text-slate-400 text-sm mt-1">
            {isEdit ? tr('serverEditor.editDesc') : tr('serverEditor.addDesc')}
          </p>
        </div>
      </div>

      <form onSubmit={handleSubmit} className="space-y-6">
        {/* 连接信息 */}
        <div className="bg-slate-900 border border-slate-800 rounded-2xl p-6 space-y-4">
          <h3 className="text-xs font-semibold text-slate-400 uppercase tracking-wider mb-1">{tr('serverEditor.connection')}</h3>

          <div>
            <label className="block text-xs font-medium text-slate-400 mb-1.5 ml-1">{tr('serverEditor.name')}</label>
            <input
              type="text"
              value={form.name}
              onChange={(e) => setForm({ ...form, name: e.target.value })}
              placeholder={tr('serverEditor.name')}
              className={inputClass}
              required
            />
          </div>

          <div className="grid grid-cols-3 gap-4">
            <div className="col-span-2">
              <label className="block text-xs font-medium text-slate-400 mb-1.5 ml-1">{tr('serverEditor.host')}</label>
              <input
                type="text"
                value={form.host}
                onChange={(e) => setForm({ ...form, host: e.target.value })}
                placeholder="192.168.1.100"
                className={inputClass}
                required
              />
            </div>
            <div>
              <label className="block text-xs font-medium text-slate-400 mb-1.5 ml-1">{tr('serverEditor.port')}</label>
              <input
                type="number"
                value={form.port}
                onChange={(e) => setForm({ ...form, port: parseInt(e.target.value) || 22 })}
                className={inputClass}
              />
            </div>
          </div>

          <div>
            <label className="block text-xs font-medium text-slate-400 mb-1.5 ml-1">{tr('serverEditor.username')}</label>
            <input
              type="text"
              value={form.user}
              onChange={(e) => setForm({ ...form, user: e.target.value })}
              placeholder="root"
              className={inputClass}
              required
            />
          </div>
        </div>

        {/* 认证方式 */}
        <div className="bg-slate-900 border border-slate-800 rounded-2xl p-6 space-y-4">
          <h3 className="text-xs font-semibold text-slate-400 uppercase tracking-wider mb-1">{tr('serverEditor.auth')}</h3>

          <div className="flex gap-1 bg-slate-800 rounded-xl p-1">
            {(['password', 'key', 'agent'] as const).map((m) => (
              <button
                key={m}
                type="button"
                onClick={() => setForm({ ...form, authMethod: m })}
                className={`flex-1 py-2 px-3 rounded-lg text-xs font-medium transition-all ${
                  form.authMethod === m
                    ? 'bg-slate-700 text-white shadow-sm'
                    : 'text-slate-500 hover:text-slate-300'
                }`}
              >
                {m === 'password' ? tr('serverEditor.password') : m === 'key' ? tr('serverEditor.key') : tr('serverEditor.agent')}
              </button>
            ))}
          </div>

          {form.authMethod === 'password' && (
            <div>
              <label className="block text-xs font-medium text-slate-400 mb-1.5 ml-1">{tr('serverEditor.password')}</label>
              <input
                type="password"
                value={form.password}
                onChange={(e) => setForm({ ...form, password: e.target.value })}
                placeholder={tr('login.placeholder')}
                className={inputClass}
              />
            </div>
          )}

          {form.authMethod === 'key' && (
            <>
              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1.5 ml-1">{tr('serverEditor.keyPath')}</label>
                <input
                  type="text"
                  value={form.keyPath}
                  onChange={(e) => setForm({ ...form, keyPath: e.target.value })}
                  placeholder="~/.ssh/id_rsa"
                  className={inputClass}
                />
              </div>
              <div className="flex items-center gap-3">
                <div className="flex-1 h-px bg-slate-800" />
                <span className="text-[11px] text-slate-600 uppercase tracking-wider">{tr('serverEditor.orPaste')}</span>
                <div className="flex-1 h-px bg-slate-800" />
              </div>
              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1.5 ml-1">{tr('serverEditor.keyContent')}</label>
                <textarea
                  value={form.keyContent}
                  onChange={(e) => setForm({ ...form, keyContent: e.target.value })}
                  placeholder="-----BEGIN OPENSSH PRIVATE KEY-----&#10;...&#10;-----END OPENSSH PRIVATE KEY-----"
                  rows={4}
                  className={inputClass + " resize-none"}
                />
              </div>
              <div>
                <label className="block text-xs font-medium text-slate-400 mb-1.5 ml-1">{tr('serverEditor.passphrase')}</label>
                <input
                  type="password"
                  value={form.passphrase}
                  onChange={(e) => setForm({ ...form, passphrase: e.target.value })}
                  placeholder={tr('serverEditor.passphrase')}
                  className={inputClass}
                />
              </div>
            </>
          )}

          {form.authMethod === 'agent' && (
            <div className="p-4 bg-slate-800/50 rounded-xl text-xs text-slate-400 leading-relaxed">
              {tr('serverEditor.agentDesc')}
            </div>
          )}
        </div>

        {/* 反馈 */}
        {testResult && (
          <div className={`p-4 rounded-xl text-sm font-medium ${
            testResult.ok
              ? 'bg-emerald-500/10 text-emerald-400 border border-emerald-500/20'
              : 'bg-red-500/10 text-red-400 border border-red-500/20'
          }`}>
            {testResult.msg}
          </div>
        )}

        {error && (
          <div className="p-4 bg-red-500/10 text-red-400 border border-red-500/20 rounded-xl text-sm font-medium">
            {error}
          </div>
        )}

        {/* 操作按钮 */}
        <div className="flex items-center justify-between pt-2">
          <div>
            {isEdit && (
              <button
                type="button"
                onClick={handleTest}
                disabled={testing}
                className="px-4 py-2.5 rounded-xl text-sm font-medium border border-slate-700 text-slate-300 hover:bg-slate-800 transition-colors disabled:opacity-50"
              >
                {testing ? tr('serverEditor.testing') : tr('serverEditor.testConn')}
              </button>
            )}
          </div>
          <div className="flex gap-3">
            <button
              type="button"
              onClick={() => onNavigate('servers')}
              className="px-4 py-2.5 rounded-xl text-sm font-medium text-slate-400 hover:text-white transition-colors"
            >
              {tr('serverEditor.cancel')}
            </button>
            <button
              type="submit"
              disabled={saving}
              className="px-5 py-2.5 bg-emerald-500 text-white rounded-xl text-sm font-medium hover:bg-emerald-600 transition-colors shadow-lg shadow-emerald-500/25 disabled:opacity-50"
            >
              {saving ? tr('serverEditor.saving') : tr('serverEditor.save')}
            </button>
          </div>
        </div>
      </form>
    </div>
  )
}
