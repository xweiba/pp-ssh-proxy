import { useState, useEffect, useCallback } from 'react'
import Layout from './components/Layout'
import Dashboard from './pages/Dashboard'
import Servers from './pages/Servers'
import ServerEditor from './pages/ServerEditor'
import ProxyEditor from './pages/ProxyEditor'
import Settings from './pages/Settings'
import Login from './pages/Login'
import { getToken, clearToken, authApi } from './api/client'
import { Page } from './types'
import { useTranslation } from './i18n/useTranslation'

interface PageState {
  page: Page
  editId?: string
}

function App() {
  const { tr } = useTranslation()
  const [authenticated, setAuthenticated] = useState<boolean | null>(null) // null = checking
  const [pageState, setPageState] = useState<PageState>({ page: 'dashboard' })

  // Check if token is valid on mount
  useEffect(() => {
    const token = getToken()
    if (!token) {
      setAuthenticated(false)
      return
    }
    authApi.check()
      .then(() => setAuthenticated(true))
      .catch(() => {
        clearToken()
        setAuthenticated(false)
      })
  }, [])

  const handleLogin = useCallback(() => {
    setAuthenticated(true)
  }, [])

  const handleLogout = useCallback(() => {
    clearToken()
    setAuthenticated(false)
  }, [])

  const navigate = (page: Page, editId?: string) => {
    setPageState({ page, editId })
  }

  // Still checking auth
  if (authenticated === null) {
    return (
      <div className="min-h-screen bg-slate-950 flex items-center justify-center">
        <div className="flex items-center gap-3 text-slate-400 text-sm">
          <svg className="w-5 h-5 animate-spin" fill="none" viewBox="0 0 24 24">
            <circle className="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" strokeWidth="4" />
            <path className="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4z" />
          </svg>
          {tr('common.loading')}
        </div>
      </div>
    )
  }

  // Not authenticated — show login
  if (!authenticated) {
    return <Login onLogin={handleLogin} />
  }

  // Authenticated — show main app
  const renderPage = () => {
    switch (pageState.page) {
      case 'dashboard':
        return <Dashboard onNavigate={navigate} />
      case 'servers':
        return <Servers onNavigate={navigate} />
      case 'server-editor':
        return <ServerEditor serverId={pageState.editId} onNavigate={navigate} />
      case 'proxy-editor':
        return <ProxyEditor proxyId={pageState.editId} onNavigate={navigate} />
      case 'settings':
        return <Settings onNavigate={navigate} onLogout={handleLogout} />
      default:
        return <Dashboard onNavigate={navigate} />
    }
  }

  return (
    <Layout currentPage={pageState.page} onNavigate={navigate}>
      {renderPage()}
    </Layout>
  )
}

export default App
