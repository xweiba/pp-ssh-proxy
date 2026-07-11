import { useState } from 'react'
import { authApi, setToken } from '../api/client'
import { useTranslation } from '../i18n/useTranslation'

interface LoginProps {
  onLogin: () => void
}

export default function Login({ onLogin }: LoginProps) {
  const { tr } = useTranslation()
  const [password, setPassword] = useState('')
  const [error, setError] = useState<string | null>(null)
  const [loading, setLoading] = useState(false)

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setError(null)
    setLoading(true)
    try {
      const res = await authApi.login(password)
      setToken(res.token)
      onLogin()
    } catch (err) {
      setError(err instanceof Error ? err.message : tr('auth.failed'))
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="min-h-screen bg-slate-950 flex items-center justify-center p-4">
      <div className="w-full max-w-sm">
        <div className="text-center mb-8">
          <div className="w-14 h-14 mx-auto mb-4 rounded-2xl bg-gradient-to-br from-emerald-400 to-teal-500 flex items-center justify-center shadow-lg shadow-emerald-500/20">
            <svg className="w-7 h-7 text-white" fill="none" viewBox="0 0 24 24" stroke="currentColor">
              <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M7.5 21L3 16.5m0 0L7.5 12M3 16.5h13.5m0-13.5L21 7.5m0 0L16.5 12M21 7.5H7.5" />
            </svg>
          </div>
          <h1 className="text-xl font-bold text-white tracking-tight">{tr('login.title')}</h1>
          <p className="text-sm text-slate-500 mt-1">{tr('login.subtitle')}</p>
        </div>

        <form onSubmit={handleSubmit} className="bg-slate-900 border border-slate-800 rounded-2xl p-6 space-y-4">
          <div>
            <label className="block text-xs font-medium text-slate-400 mb-1.5 ml-1">{tr('login.password')}</label>
            <input type="password" value={password} onChange={(e) => setPassword(e.target.value)}
              placeholder={tr('login.placeholder')} autoFocus
              className="w-full px-3.5 py-2.5 bg-slate-800/70 border border-slate-700 rounded-xl text-sm text-white placeholder:text-slate-500 focus:outline-none focus:ring-2 focus:ring-emerald-500/30 focus:border-emerald-500/50 transition-all" required />
          </div>
          {error && (
            <div className="p-3 bg-red-500/10 text-red-400 border border-red-500/20 rounded-xl text-sm font-medium">{error}</div>
          )}
          <button type="submit" disabled={loading}
            className="w-full py-2.5 bg-emerald-500 text-white rounded-xl text-sm font-medium hover:bg-emerald-600 transition-colors shadow-lg shadow-emerald-500/25 disabled:opacity-50">
            {loading ? tr('login.loggingIn') : tr('login.button')}
          </button>
        </form>

        <div className="text-center mt-4 space-y-1">
          <p className="text-[11px] text-slate-600">{tr('login.defaultPass')}</p>
          <p className="text-[11px] text-slate-700" dangerouslySetInnerHTML={{ __html: tr('login.resetHint') }} />
        </div>
      </div>
    </div>
  )
}
