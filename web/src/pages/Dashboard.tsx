import { useState } from 'react'
import { Page } from '../types'
import { useTranslation } from '../i18n/useTranslation'
import { useProxies } from '../hooks/useProxies'
import { useWebSocket } from '../hooks/useWebSocket'
import { useServers } from '../hooks/useServers'
import { proxiesApi } from '../api/client'
import StatusBadge from '../components/StatusBadge'
import ProxyChain from '../components/ProxyChain'
import TrafficMonitor from '../components/TrafficMonitor'
import ConfirmDialog from '../components/ConfirmDialog'

interface DashboardProps {
  onNavigate: (page: Page, editId?: string) => void
}

export default function Dashboard({ onNavigate }: DashboardProps) {
  const { tr } = useTranslation()
  const { proxies, loading, refetch } = useProxies()
  const { servers } = useServers()
  const { statuses } = useWebSocket()
  const [toggling, setToggling] = useState<string | null>(null)
  const [confirmDelete, setConfirmDelete] = useState<string | null>(null)

  const getStatus = (proxyId: string) => statuses.find((s) => s.proxyId === proxyId)
  const runningCount = statuses.filter((s) => s.running).length
  const totalBytesIn = statuses.reduce((sum, s) => sum + s.bytesIn, 0)
  const totalBytesOut = statuses.reduce((sum, s) => sum + s.bytesOut, 0)

  const handleToggle = async (proxyId: string, running: boolean) => {
    setToggling(proxyId)
    try {
      if (running) {
        await proxiesApi.stop(proxyId)
      } else {
        await proxiesApi.start(proxyId)
      }
      refetch()
    } catch (err) {
      console.error('切换失败:', err)
    } finally {
      setToggling(null)
    }
  }

  const handleDelete = async (proxyId: string) => {
    try {
      await proxiesApi.delete(proxyId)
      setConfirmDelete(null)
      refetch()
    } catch (err) {
      console.error('删除失败:', err)
    }
  }

  const formatBytes = (bytes: number): string => {
    if (bytes < 1024) return `${bytes} B`
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
    if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
    return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`
  }

  if (loading) {
    return (
      <div className="flex items-center justify-center h-64">
        <div className="flex items-center gap-3 text-slate-400">
          <svg className="w-5 h-5 animate-spin" fill="none" viewBox="0 0 24 24">
            <circle className="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" strokeWidth="4" />
            <path className="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4z" />
          </svg>
          {tr('dashboard.loading')}
        </div>
      </div>
    )
  }

  return (
    <div className="animate-slide-up">
      {/* Header */}
      <div className="flex items-center justify-between mb-8">
        <div>
          <h2 className="text-2xl font-bold text-white tracking-tight">{tr('dashboard.title')}</h2>
          <p className="text-slate-400 text-sm mt-1">{tr('dashboard.subtitle')}</p>
        </div>
        <button
          onClick={() => onNavigate('proxy-editor')}
          disabled={servers.length === 0}
          className="flex items-center gap-2 px-4 py-2.5 bg-emerald-500 text-white rounded-xl text-sm font-medium hover:bg-emerald-600 transition-colors shadow-lg shadow-emerald-500/25 disabled:opacity-40 disabled:cursor-not-allowed"
        >
          <svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M12 4.5v15m7.5-7.5h-15" />
          </svg>
          {tr('dashboard.newProxy')}
        </button>
      </div>

      {/* Stats bar */}
      {proxies.length > 0 && (
        <div className="grid grid-cols-4 gap-4 mb-8">
          <div className="bg-slate-900 border border-slate-800 rounded-2xl p-4">
            <div className="text-xs text-slate-500 mb-1 font-medium uppercase tracking-wider">{tr('dashboard.stats.proxies')}</div>
            <div className="flex items-baseline gap-2">
              <span className="text-2xl font-bold text-white">{runningCount}</span>
              <span className="text-sm text-slate-500">/ {proxies.length} {tr('dashboard.stats.running')}</span>
            </div>
          </div>
          <div className="bg-slate-900 border border-slate-800 rounded-2xl p-4">
            <div className="text-xs text-slate-500 mb-1 font-medium uppercase tracking-wider">{tr('dashboard.stats.download')}</div>
            <span className="text-2xl font-bold text-white font-mono">{formatBytes(totalBytesIn)}</span>
          </div>
          <div className="bg-slate-900 border border-slate-800 rounded-2xl p-4">
            <div className="text-xs text-slate-500 mb-1 font-medium uppercase tracking-wider">{tr('dashboard.stats.upload')}</div>
            <span className="text-2xl font-bold text-white font-mono">{formatBytes(totalBytesOut)}</span>
          </div>
          <div className="bg-slate-900 border border-slate-800 rounded-2xl p-4">
            <div className="text-xs text-slate-500 mb-1 font-medium uppercase tracking-wider">{tr('dashboard.stats.servers')}</div>
            <span className="text-2xl font-bold text-white">{servers.length}</span>
          </div>
        </div>
      )}

      {/* Proxy Cards */}
      {proxies.length === 0 ? (
        <div className="text-center py-20">
          <div className="w-20 h-20 mx-auto mb-6 rounded-2xl bg-slate-900 border border-slate-800 flex items-center justify-center">
            <svg className="w-10 h-10 text-slate-600" fill="none" viewBox="0 0 24 24" stroke="currentColor">
              <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={1.5}
                d="M7.5 21L3 16.5m0 0L7.5 12M3 16.5h13.5m0-13.5L21 7.5m0 0L16.5 12M21 7.5H7.5" />
            </svg>
          </div>
          <h3 className="text-lg font-semibold text-white mb-2">{tr('dashboard.empty.title')}</h3>
          <p className="text-slate-500 text-sm mb-6 max-w-md mx-auto">
            {servers.length === 0
              ? tr('dashboard.empty.noServers')
              : tr('dashboard.empty.hasServers')}
          </p>
          {servers.length === 0 ? (
            <button
              onClick={() => onNavigate('server-editor')}
              className="inline-flex items-center gap-2 px-4 py-2.5 bg-slate-800 text-white rounded-xl text-sm font-medium hover:bg-slate-700 transition-colors border border-slate-700"
            >
              {tr('dashboard.empty.addServer')}
            </button>
          ) : (
            <button
              onClick={() => onNavigate('proxy-editor')}
              className="inline-flex items-center gap-2 px-4 py-2.5 bg-emerald-500 text-white rounded-xl text-sm font-medium hover:bg-emerald-600 transition-colors shadow-lg shadow-emerald-500/25"
            >
              {tr('dashboard.empty.createProxy')}
            </button>
          )}
        </div>
      ) : (
        <div className="space-y-4">
          {proxies.map((proxy) => {
            const status = getStatus(proxy.id)
            const running = status?.running ?? false
            const isToggling = toggling === proxy.id

            return (
              <div
                key={proxy.id}
                className="bg-slate-900 border border-slate-800 rounded-2xl p-6 hover:border-slate-700/50 transition-all duration-200"
              >
                {/* Top row */}
                <div className="flex items-start justify-between mb-5">
                  <div className="flex items-center gap-3">
                    <div className={`w-2 h-2 rounded-full mt-1.5 ${running ? 'bg-emerald-400 shadow-[0_0_8px_rgba(0,212,170,0.5)]' : 'bg-slate-600'}`} />
                    <div>
                      <h3 className="text-base font-semibold text-white">{proxy.name}</h3>
                      <div className="flex items-center gap-2 mt-0.5">
                        <span className={`inline-flex items-center px-1.5 py-0.5 rounded text-[10px] font-bold uppercase tracking-wider ${
                          (status?.type || proxy.type) === 'socks5' ? 'bg-purple-500/10 text-purple-400 border border-purple-500/20' :
                          (status?.type || proxy.type) === 'socks4' ? 'bg-blue-500/10 text-blue-400 border border-blue-500/20' :
                          'bg-orange-500/10 text-orange-400 border border-orange-500/20'
                        }`}>
                          {(status?.type || proxy.type || 'socks5').toUpperCase()}
                        </span>
                        {proxy.lanAccess && (
                          <span className="text-[10px] text-blue-400/70" title={tr('proxyEditor.lanAccess')}>🌐</span>
                        )}
                        {proxy.enabled && (
                          <span className="text-[10px] text-blue-400/70" title={tr('settings.autoStart')}>⚡</span>
                        )}
                        {proxy.authUser && (
                          <span className="text-[10px] text-amber-500/70" title={tr('servers.table.auth')}>🔒</span>
                        )}
                        <StatusBadge running={running} error={status?.error} />
                        <span className="text-xs text-slate-600 font-mono">
                          :{proxy.localPort}
                        </span>
                      </div>
                    </div>
                  </div>
                  <div className="flex items-center gap-1">
                    <button
                      onClick={() => onNavigate('proxy-editor', proxy.id)}
                      className="p-2 rounded-lg text-slate-500 hover:text-slate-300 hover:bg-slate-800 transition-colors"
                      title={tr('dashboard.card.edit')}
                    >
                      <svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                        <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={1.5}
                          d="M16.862 4.487l1.687-1.688a1.875 1.875 0 112.652 2.652L10.582 16.07a4.5 4.5 0 01-1.897 1.13L6 18l.8-2.685a4.5 4.5 0 011.13-1.897l8.932-8.931zm0 0L19.5 7.125M18 14v4.75A2.25 2.25 0 0115.75 21H5.25A2.25 2.25 0 013 18.75V8.25A2.25 2.25 0 015.25 6H10" />
                      </svg>
                    </button>
                    <button
                      onClick={() => setConfirmDelete(proxy.id)}
                      className="p-2 rounded-lg text-slate-500 hover:text-red-400 hover:bg-slate-800 transition-colors"
                      title={tr('dashboard.card.delete')}
                    >
                      <svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                        <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={1.5}
                          d="M14.74 9l-.346 9m-4.788 0L9.26 9m9.968-3.21c.342.052.682.107 1.022.166m-1.022-.165L18.16 19.673a2.25 2.25 0 01-2.244 2.077H8.084a2.25 2.25 0 01-2.244-2.077L4.772 5.79m14.456 0a48.108 48.108 0 00-3.478-.397m-12 .562c.34-.059.68-.114 1.022-.165m0 0a48.11 48.11 0 013.478-.397m7.5 0v-.916c0-1.18-.91-2.164-2.09-2.201a51.964 51.964 0 00-3.32 0c-1.18.037-2.09 1.022-2.09 2.201v.916m7.5 0a48.667 48.667 0 00-7.5 0" />
                      </svg>
                    </button>
                  </div>
                </div>

                {/* Chain visualization */}
                <div className="mb-5 pl-5">
                  <ProxyChain hops={proxy.hops} running={running} localPort={proxy.localPort} />
                </div>

                {/* Bottom bar */}
                <div className="flex items-center justify-between pt-4 border-t border-slate-800/50">
                  {running && status ? (
                    <TrafficMonitor
                      bytesIn={status.bytesIn}
                      bytesOut={status.bytesOut}
                      activeConns={status.activeConns}
                    />
                  ) : (
                    <div className="flex items-center gap-4 text-xs text-slate-600">
                      <span className="font-mono">{tr('common.port')} {proxy.localPort}</span>
                      <span>·</span>
                      <span>{proxy.hops.length} {tr('dashboard.card.hop')}</span>
                    </div>
                  )}

                  <button
                    onClick={() => handleToggle(proxy.id, running)}
                    disabled={isToggling}
                    className={`relative inline-flex h-7 w-12 items-center rounded-full transition-all duration-200 focus:outline-none ${
                      running
                        ? 'bg-emerald-500'
                        : 'bg-slate-700'
                    } ${isToggling ? 'opacity-50 cursor-wait' : 'cursor-pointer hover:opacity-90'}`}
                  >
                    <span
                      className={`inline-block h-5 w-5 transform rounded-full bg-white shadow-sm transition-transform duration-200 ${
                        running ? 'translate-x-6' : 'translate-x-0.5'
                      }`}
                    />
                  </button>
                </div>
              </div>
            )
          })}
        </div>
      )}

      {/* Delete confirmation */}
      {confirmDelete && (
        <ConfirmDialog
          title={tr('dashboard.delete.title')}
          message={tr('dashboard.delete.message')}
          confirmLabel={tr('dashboard.delete.confirm')}
          danger
          onConfirm={() => handleDelete(confirmDelete)}
          onCancel={() => setConfirmDelete(null)}
        />
      )}
    </div>
  )
}
