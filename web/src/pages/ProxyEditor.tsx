import { useState, useEffect } from 'react'
import { Page, Hop, ProxyType } from '../types'
import { useTranslation } from '../i18n/useTranslation'
import { useServers } from '../hooks/useServers'
import { useProxies } from '../hooks/useProxies'
import { proxiesApi } from '../api/client'

interface ProxyEditorProps {
  proxyId?: string
  onNavigate: (page: Page) => void
}

const emptyProxy = {
  name: '',
  type: 'socks5' as ProxyType,
  localPort: 1080,
  hops: [] as Hop[],
  authUser: '',
  authPass: '',
  lanAccess: false,
  enabled: false,
}

export default function ProxyEditor({ proxyId, onNavigate }: ProxyEditorProps) {
  const { tr } = useTranslation()
  const { servers } = useServers()
  const { proxies, refetch } = useProxies()
  const [form, setForm] = useState(emptyProxy)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const isEdit = !!proxyId

  const protocolLabels: Record<ProxyType, { label: string; desc: string; usage: string }> = {
    socks5: { label: 'SOCKS5', desc: tr('protocol.socks5'), usage: tr('protocol.socks5Usage').replace('{port}', String(form.localPort)) },
    socks4: { label: 'SOCKS4', desc: tr('protocol.socks4'), usage: tr('protocol.socks4Usage').replace('{port}', String(form.localPort)) },
    http: { label: 'HTTP', desc: tr('protocol.http'), usage: tr('protocol.httpUsage').replace('{port}', String(form.localPort)) },
  }

  useEffect(() => {
    if (proxyId && proxies.length > 0) {
      const existing = proxies.find((p) => p.id === proxyId)
      if (existing) {
        setForm({
          name: existing.name,
          type: existing.type || 'socks5',
          localPort: existing.localPort,
          hops: existing.hops,
          authUser: existing.authUser || '',
          authPass: existing.authPass || '',
          lanAccess: existing.lanAccess || false,
          enabled: existing.enabled,
        })
      }
    }
  }, [proxyId, proxies])

  const addHop = () => {
    if (servers.length === 0) return
    setForm({ ...form, hops: [...form.hops, { serverId: servers[0].id }] })
  }

  const removeHop = (i: number) => setForm({ ...form, hops: form.hops.filter((_, idx) => idx !== i) })
  const updateHop = (i: number, sid: string) => {
    const next = [...form.hops]; next[i] = { serverId: sid }; setForm({ ...form, hops: next })
  }
  const moveHop = (i: number, dir: 'up' | 'down') => {
    const t = dir === 'up' ? i - 1 : i + 1
    if (t < 0 || t >= form.hops.length) return
    const next = [...form.hops]; [next[i], next[t]] = [next[t], next[i]]; setForm({ ...form, hops: next })
  }

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setError(null)
    if (form.hops.length === 0) { setError(tr('proxyEditor.atLeastOne')); return }
    setSaving(true)
    try {
      if (isEdit && proxyId) await proxiesApi.update(proxyId, form)
      else await proxiesApi.create(form)
      await refetch()
      onNavigate('dashboard')
    } catch (err) {
      setError(err instanceof Error ? err.message : tr('save.fail'))
    } finally { setSaving(false) }
  }

  const inputClass = "w-full px-3.5 py-2.5 bg-slate-800/70 border border-slate-700 rounded-xl text-sm text-white placeholder:text-slate-500 focus:outline-none focus:ring-2 focus:ring-emerald-500/30 focus:border-emerald-500/50 transition-all"
  const info = protocolLabels[form.type]
  const chainNoServerParts = tr('proxyEditor.chainNoServer').split(tr('proxyEditor.chainAddServer'))

  return (
    <div className="max-w-2xl animate-slide-up">
      <div className="flex items-center gap-4 mb-8">
        <button onClick={() => onNavigate('dashboard')} className="p-2 rounded-lg text-slate-500 hover:text-slate-300 hover:bg-slate-800 transition-colors">
          <svg className="w-5 h-5" fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={1.5} d="M10.5 19.5L3 12m0 0l7.5-7.5M3 12h18" />
          </svg>
        </button>
        <div>
          <h2 className="text-2xl font-bold text-white tracking-tight">{isEdit ? tr('proxyEditor.edit') : tr('proxyEditor.add')}</h2>
          <p className="text-slate-400 text-sm mt-1">{tr('proxyEditor.desc')}</p>
        </div>
      </div>

      <form onSubmit={handleSubmit} className="space-y-6">
        {/* Proxy Settings */}
        <div className="bg-slate-900 border border-slate-800 rounded-2xl p-6 space-y-4">
          <h3 className="text-xs font-semibold text-slate-400 uppercase tracking-wider">{tr('proxyEditor.settings')}</h3>

          <div>
            <label className="block text-xs font-medium text-slate-400 mb-1.5 ml-1">{tr('proxyEditor.name')}</label>
            <input type="text" value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} placeholder={tr('proxyEditor.name')} className={inputClass} required />
          </div>

          {/* Protocol selector */}
          <div>
            <label className="block text-xs font-medium text-slate-400 mb-1.5 ml-1">{tr('proxyEditor.protocol')}</label>
            <div className="flex gap-1 bg-slate-800 rounded-xl p-1">
              {(Object.keys(protocolLabels) as ProxyType[]).map((pt) => (
                <button
                  key={pt}
                  type="button"
                  onClick={() => setForm({ ...form, type: pt })}
                  className={`flex-1 py-2 px-3 rounded-lg text-xs font-medium transition-all ${
                    form.type === pt
                      ? 'bg-slate-700 text-white shadow-sm'
                      : 'text-slate-500 hover:text-slate-300'
                  }`}
                >
                  {protocolLabels[pt].label}
                </button>
              ))}
            </div>
            <p className="text-xs text-slate-600 mt-1.5 ml-1">{info.desc}</p>
          </div>

          <div>
            <label className="block text-xs font-medium text-slate-400 mb-1.5 ml-1">{tr('proxyEditor.port')}</label>
            <input type="number" value={form.localPort} onChange={(e) => setForm({ ...form, localPort: parseInt(e.target.value) || 1080 })} className={`w-32 ${inputClass}`} />
            <p className="text-xs text-slate-600 mt-1.5 ml-1">
              {tr('proxyEditor.portHint')} <code className="text-emerald-400 bg-slate-800 px-1.5 py-0.5 rounded text-[11px] font-mono">{info.usage.replace('{port}', String(form.localPort))}</code>
            </p>
          </div>

          {/* LAN access */}
          <div className="pt-2 border-t border-slate-800">
            <div className="flex items-center justify-between">
              <div>
                <span className="text-sm text-white">{tr('proxyEditor.lanAccess')}</span>
                <p className="text-xs text-slate-500 mt-0.5">
                  {form.lanAccess ? tr('proxyEditor.lanOn') : tr('proxyEditor.lanOff')}
                </p>
              </div>
              <button
                type="button"
                onClick={() => setForm({ ...form, lanAccess: !form.lanAccess })}
                className={`relative inline-flex h-7 w-12 items-center rounded-full transition-all duration-200 focus:outline-none ${
                  form.lanAccess ? 'bg-blue-500' : 'bg-slate-700'
                }`}
              >
                <span className={`inline-block h-5 w-5 transform rounded-full bg-white shadow-sm transition-transform duration-200 ${
                  form.lanAccess ? 'translate-x-6' : 'translate-x-0.5'
                }`} />
              </button>
            </div>
            {form.lanAccess && (
              <p className="text-[11px] text-blue-400/70 mt-2 ml-1">
                {tr('proxyEditor.lanWarn')}
              </p>
            )}
          </div>

          {/* Auth */}
          <div className="pt-2 border-t border-slate-800">
            <label className="block text-xs font-medium text-slate-400 mb-3 ml-1">{tr('proxyEditor.auth')}</label>
            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className="block text-[11px] text-slate-500 mb-1 ml-1">{tr('proxyEditor.authUser')}</label>
                <input
                  type="text"
                  value={form.authUser}
                  onChange={(e) => setForm({ ...form, authUser: e.target.value })}
                  placeholder={tr('proxyEditor.authEmpty')}
                  className={inputClass.replace('font-mono', '')}
                />
              </div>
              <div>
                <label className="block text-[11px] text-slate-500 mb-1 ml-1">{tr('proxyEditor.authPass')}</label>
                <input
                  type="password"
                  value={form.authPass}
                  onChange={(e) => setForm({ ...form, authPass: e.target.value })}
                  placeholder={tr('proxyEditor.authEmpty')}
                  className={inputClass.replace('font-mono', '')}
                />
              </div>
            </div>
            {form.authUser && (
              <p className="text-[11px] text-amber-400/70 mt-2 ml-1">
                {form.type === 'socks5' && tr('proxyEditor.authSocks5')}
                {form.type === 'socks4' && tr('proxyEditor.authSocks4')}
                {form.type === 'http' && tr('proxyEditor.authHttp')}
              </p>
            )}
          </div>

          {/* Auto-start toggle */}
          <div className="pt-2 border-t border-slate-800">
            <div className="flex items-center justify-between">
              <div>
                <span className="text-sm text-white">{tr('proxyEditor.autoStart')}</span>
                <p className="text-xs text-slate-500 mt-0.5">{tr('proxyEditor.autoStartDesc')}</p>
              </div>
              <button
                type="button"
                onClick={() => setForm({ ...form, enabled: !form.enabled })}
                className={`relative inline-flex h-7 w-12 items-center rounded-full transition-all duration-200 focus:outline-none ${
                  form.enabled ? 'bg-emerald-500' : 'bg-slate-700'
                }`}
              >
                <span
                  className={`inline-block h-5 w-5 transform rounded-full bg-white shadow-sm transition-transform duration-200 ${
                    form.enabled ? 'translate-x-6' : 'translate-x-0.5'
                  }`}
                />
              </button>
            </div>
          </div>
        </div>

        {/* Proxy Chain */}
        <div className="bg-slate-900 border border-slate-800 rounded-2xl p-6 space-y-4">
          <div className="flex items-center justify-between">
            <h3 className="text-xs font-semibold text-slate-400 uppercase tracking-wider">{tr('proxyEditor.chain')}</h3>
            <span className="text-[11px] text-slate-600 font-mono">{form.hops.length} {tr('proxyEditor.chainHop')}</span>
          </div>

          {servers.length === 0 && (
            <div className="p-3 bg-amber-500/10 border border-amber-500/20 rounded-xl text-sm text-amber-400">
              {chainNoServerParts[0]}
              <button type="button" onClick={() => onNavigate('server-editor')} className="underline hover:text-amber-300 font-medium mx-1">{tr('proxyEditor.chainAddServer')}</button>
              {chainNoServerParts[1]}
            </div>
          )}

          {form.hops.length > 0 && (
            <div className="flex items-center gap-0.5 py-3 overflow-x-auto">
              <span className="px-2.5 py-1.5 bg-slate-800 border border-slate-700 rounded-lg text-[11px] font-mono text-slate-300 whitespace-nowrap">
                {form.type === 'http' ? 'HTTP' : form.type.toUpperCase()} :{form.localPort}
              </span>
              {form.hops.map((hop, i) => {
                const s = servers.find((sv) => sv.id === hop.serverId)
                return (
                  <span key={i} className="flex items-center gap-0.5">
                    <span className="text-slate-700 mx-0.5 text-xs">→</span>
                    <span className="px-2.5 py-1.5 bg-slate-800 border border-slate-700 rounded-lg text-[11px] font-medium text-white whitespace-nowrap">{s?.name || '?'}</span>
                  </span>
                )
              })}
              <span className="text-slate-700 mx-0.5 text-xs">→</span>
              <span className="px-2.5 py-1.5 bg-slate-800/50 border border-slate-700/50 rounded-lg text-[11px] text-slate-500 whitespace-nowrap">{'🌐 '}{tr('proxyEditor.chainInternet')}</span>
            </div>
          )}

          <div className="space-y-2">
            {form.hops.map((hop, i) => (
              <div key={i} className="flex items-center gap-2.5 p-3 bg-slate-800/40 border border-slate-700/50 rounded-xl">
                <span className="text-[11px] font-bold text-slate-600 w-5 text-center font-mono">{i + 1}</span>
                <select value={hop.serverId} onChange={(e) => updateHop(i, e.target.value)}
                  className="flex-1 px-3 py-2 bg-slate-800 border border-slate-700 rounded-lg text-sm text-white focus:outline-none focus:ring-2 focus:ring-emerald-500/30 focus:border-emerald-500/50">
                  {servers.map((s) => (
                    <option key={s.id} value={s.id}>{s.name} ({s.host}:{s.port})</option>
                  ))}
                </select>
                <button type="button" onClick={() => moveHop(i, 'up')} disabled={i === 0}
                  className="p-1.5 rounded-lg text-slate-500 hover:text-slate-300 hover:bg-slate-700 disabled:opacity-30 transition-colors" title="上移">
                  <svg className="w-3.5 h-3.5" fill="none" viewBox="0 0 24 24" stroke="currentColor"><path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M4.5 15.75l7.5-7.5 7.5 7.5" /></svg>
                </button>
                <button type="button" onClick={() => moveHop(i, 'down')} disabled={i === form.hops.length - 1}
                  className="p-1.5 rounded-lg text-slate-500 hover:text-slate-300 hover:bg-slate-700 disabled:opacity-30 transition-colors" title="下移">
                  <svg className="w-3.5 h-3.5" fill="none" viewBox="0 0 24 24" stroke="currentColor"><path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M19.5 8.25l-7.5 7.5-7.5-7.5" /></svg>
                </button>
                <button type="button" onClick={() => removeHop(i)}
                  className="p-1.5 rounded-lg text-slate-500 hover:text-red-400 hover:bg-slate-700 transition-colors" title="移除">
                  <svg className="w-3.5 h-3.5" fill="none" viewBox="0 0 24 24" stroke="currentColor"><path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M6 18L18 6M6 6l12 12" /></svg>
                </button>
              </div>
            ))}
          </div>

          <button type="button" onClick={addHop} disabled={servers.length === 0}
            className="w-full py-3 border-2 border-dashed border-slate-700 rounded-xl text-sm text-slate-500 hover:text-slate-300 hover:border-slate-500 transition-colors disabled:opacity-40 disabled:cursor-not-allowed">
            {tr('proxyEditor.addHop')}
          </button>
        </div>

        {error && <div className="p-4 bg-red-500/10 text-red-400 border border-red-500/20 rounded-xl text-sm font-medium">{error}</div>}

        <div className="flex items-center justify-end gap-3 pt-2">
          <button type="button" onClick={() => onNavigate('dashboard')} className="px-4 py-2.5 rounded-xl text-sm font-medium text-slate-400 hover:text-white transition-colors">{tr('proxyEditor.cancel')}</button>
          <button type="submit" disabled={saving} className="px-5 py-2.5 bg-emerald-500 text-white rounded-xl text-sm font-medium hover:bg-emerald-600 transition-colors shadow-lg shadow-emerald-500/25 disabled:opacity-50">
            {saving ? tr('proxyEditor.saving') : tr('proxyEditor.save')}
          </button>
        </div>
      </form>
    </div>
  )
}
