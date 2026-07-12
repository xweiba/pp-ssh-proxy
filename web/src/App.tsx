import { useState, useEffect, useCallback } from 'react'
import Layout from './components/Layout'
import Overview from './pages/Overview'
import Nodes from './pages/Nodes'
import Subscriptions from './pages/Subscriptions'
import Connections from './pages/Connections'
import Rules from './pages/Rules'
import Logs from './pages/Logs'
import Settings from './pages/Settings'
import ServerEditor from './pages/ServerEditor'
import ProxyEditor from './pages/ProxyEditor'
import Login from './pages/Login'
import { getToken, clearToken, authApi } from './api/client'
import { Page } from './types'
import { useTranslation } from './i18n/useTranslation'

interface PageState { page: Page; editId?: string; subPage?: string }

function App() {
  const { tr } = useTranslation()
  const [authenticated, setAuthenticated] = useState<boolean | null>(null)
  const [pageState, setPageState] = useState<PageState>({ page: 'overview' })

  useEffect(() => {
    // Check if auth is enabled
    fetch('/api/auth/status').then(r => r.json()).then(d => {
      if (!d.authEnabled) { setAuthenticated(true); return }
      const token = getToken()
      if (!token) { setAuthenticated(false); return }
      authApi.check().then(() => setAuthenticated(true)).catch(() => { clearToken(); setAuthenticated(false) })
    }).catch(() => setAuthenticated(false))
  }, [])

  const handleLogin = useCallback(() => setAuthenticated(true), [])
  const handleLogout = useCallback(() => { clearToken(); setAuthenticated(false) }, [])

  const navigate = (page: Page, editId?: string, subPage?: string) => setPageState({ page, editId, subPage })

  if (authenticated === null) {
    return <div className="min-h-screen bg-slate-950 flex items-center justify-center">
      <div className="flex items-center gap-3 text-slate-400 text-sm">
        <svg className="w-5 h-5 animate-spin" fill="none" viewBox="0 0 24 24"><circle className="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" strokeWidth="4" /><path className="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4z" /></svg>
        {tr('common.loading')}
      </div></div>
  }
  if (!authenticated) return <Login onLogin={handleLogin} />

  const renderPage = () => {
    switch (pageState.page) {
      case 'overview': return <Overview onNavigate={navigate} />
      case 'nodes':
        if (pageState.subPage === 'server-editor') return <ServerEditor serverId={pageState.editId} onNavigate={navigate} />
        if (pageState.subPage === 'proxy-editor') return <ProxyEditor proxyId={pageState.editId} onNavigate={navigate} />
        return <Nodes onNavigate={navigate} />
      case 'subscriptions': return <Subscriptions />
      case 'connections': return <Connections onNavigate={navigate} />
      case 'rules': return <Rules onNavigate={navigate} />
      case 'logs': return <Logs />
      case 'settings': return <Settings onNavigate={navigate} onLogout={handleLogout} />
      default: return <Overview onNavigate={navigate} />
    }
  }

  return <Layout currentPage={pageState.page} onNavigate={navigate}>{renderPage()}</Layout>
}

export default App
