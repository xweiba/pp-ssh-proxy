import { useState } from 'react'
import { Page, Server } from '../types'
import { useTranslation } from '../i18n/useTranslation'
import { useServers } from '../hooks/useServers'
import { serversApi } from '../api/client'
import ConfirmDialog from '../components/ConfirmDialog'

interface ServersProps {
  onNavigate: (page: Page, editId?: string) => void
}

export default function Servers({ onNavigate }: ServersProps) {
  const { tr } = useTranslation()
  const { servers, loading, refetch } = useServers()
  const [testing, setTesting] = useState<string | null>(null)
  const [testResults, setTestResults] = useState<Record<string, { ok: boolean; msg: string }>>({})
  const [confirmDelete, setConfirmDelete] = useState<string | null>(null)

  const authLabels: Record<string, string> = {
    password: tr('serverEditor.password'),
    key: tr('serverEditor.key'),
    agent: tr('serverEditor.agent'),
  }

  const handleTest = async (id: string) => {
    setTesting(id)
    try {
      const result = await serversApi.test(id)
      setTestResults((prev) => ({
        ...prev,
        [id]: { ok: result.success, msg: result.success ? tr('serverEditor.connSuccess') : (result.error || tr('serverEditor.connFail')) },
      }))
    } catch (err) {
      setTestResults((prev) => ({
        ...prev,
        [id]: { ok: false, msg: err instanceof Error ? err.message : tr('status.error') },
      }))
    } finally {
      setTesting(null)
    }
  }

  const handleDelete = async (id: string) => {
    try {
      await serversApi.delete(id)
      setConfirmDelete(null)
      refetch()
    } catch (err) {
      console.error('删除失败:', err)
    }
  }

  if (loading) {
    return (
      <div className="flex items-center justify-center h-64">
        <div className="flex items-center gap-3 text-slate-400">
          <svg className="w-5 h-5 animate-spin" fill="none" viewBox="0 0 24 24">
            <circle className="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" strokeWidth="4" />
            <path className="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4z" />
          </svg>
          {tr('servers.loading')}
        </div>
      </div>
    )
  }

  return (
    <div className="animate-slide-up">
      <div className="flex items-center justify-between mb-8">
        <div>
          <h2 className="text-2xl font-bold text-white tracking-tight">{tr('servers.title')}</h2>
          <p className="text-slate-400 text-sm mt-1">{tr('servers.subtitle', { count: servers.length })}</p>
        </div>
        <button
          onClick={() => onNavigate('server-editor')}
          className="flex items-center gap-2 px-4 py-2.5 bg-emerald-500 text-white rounded-xl text-sm font-medium hover:bg-emerald-600 transition-colors shadow-lg shadow-emerald-500/25"
        >
          <svg className="w-4 h-4" fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M12 4.5v15m7.5-7.5h-15" />
          </svg>
          {tr('servers.addServer')}
        </button>
      </div>

      {servers.length === 0 ? (
        <div className="text-center py-20">
          <div className="w-20 h-20 mx-auto mb-6 rounded-2xl bg-slate-900 border border-slate-800 flex items-center justify-center">
            <svg className="w-10 h-10 text-slate-600" fill="none" viewBox="0 0 24 24" stroke="currentColor">
              <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={1.5}
                d="M5.25 14.25h13.5m-13.5 0a3 3 0 01-3-3m3 3a3 3 0 100 6h13.5a3 3 0 100-6m-16.5-3a3 3 0 013-3h13.5a3 3 0 013 3m-19.5 0a4.5 4.5 0 01.9-2.7L5.737 5.1a3.375 3.375 0 012.7-1.35h7.126c1.062 0 2.062.5 2.7 1.35l2.587 3.45a4.5 4.5 0 01.9 2.7m0 0a3 3 0 01-3 3m0 3h.008v.008h-.008v-.008zm0-6h.008v.008h-.008v-.008zm-3 6h.008v.008h-.008v-.008zm0-6h.008v.008h-.008v-.008z" />
            </svg>
          </div>
          <h3 className="text-lg font-semibold text-white mb-2">{tr('servers.empty.title')}</h3>
          <p className="text-slate-500 text-sm mb-6">{tr('servers.empty.message')}</p>
          <button
            onClick={() => onNavigate('server-editor')}
            className="inline-flex items-center gap-2 px-4 py-2.5 bg-emerald-500 text-white rounded-xl text-sm font-medium hover:bg-emerald-600 transition-colors shadow-lg shadow-emerald-500/25"
          >
            {tr('servers.addServer')}
          </button>
        </div>
      ) : (
        <div className="bg-slate-900 border border-slate-800 rounded-2xl overflow-hidden">
          <div className="grid grid-cols-12 gap-4 px-6 py-3 text-[11px] font-semibold text-slate-500 uppercase tracking-wider bg-slate-900/50 border-b border-slate-800">
            <div className="col-span-3">{tr('servers.table.name')}</div>
            <div className="col-span-3">{tr('servers.table.address')}</div>
            <div className="col-span-2">{tr('servers.table.auth')}</div>
            <div className="col-span-2">{tr('servers.table.status')}</div>
            <div className="col-span-2" />
          </div>

          {servers.map((server: Server) => {
            const r = testResults[server.id]
            return (
              <div
                key={server.id}
                className="grid grid-cols-12 gap-4 px-6 py-3.5 items-center border-b border-slate-800/50 last:border-0 hover:bg-slate-800/30 transition-colors"
              >
                <div className="col-span-3">
                  <p className="text-sm font-medium text-white">{server.name}</p>
                  <p className="text-xs text-slate-600">{server.user}</p>
                </div>
                <div className="col-span-3">
                  <code className="text-sm text-slate-300 font-mono">{server.host}:{server.port}</code>
                </div>
                <div className="col-span-2">
                  <span className="text-xs text-slate-500">{authLabels[server.authMethod] || server.authMethod}</span>
                </div>
                <div className="col-span-2">
                  {testing === server.id ? (
                    <span className="text-xs text-slate-400">{tr('servers.testing')}</span>
                  ) : r ? (
                    <span className={`text-xs font-medium ${r.ok ? 'text-emerald-400' : 'text-red-400'}`}>
                      {r.msg}
                    </span>
                  ) : (
                    <span className="text-xs text-slate-600">{tr('servers.notTested')}</span>
                  )}
                </div>
                <div className="col-span-2 flex justify-end gap-1">
                  <button
                    onClick={() => handleTest(server.id)}
                    disabled={testing === server.id}
                    className="px-2.5 py-1.5 text-xs font-medium text-slate-400 hover:text-blue-400 hover:bg-slate-800 rounded-lg transition-colors disabled:opacity-40"
                  >
                    {tr('servers.test')}
                  </button>
                  <button
                    onClick={() => onNavigate('server-editor', server.id)}
                    className="px-2.5 py-1.5 text-xs font-medium text-slate-400 hover:text-white hover:bg-slate-800 rounded-lg transition-colors"
                  >
                    {tr('servers.edit')}
                  </button>
                  <button
                    onClick={() => setConfirmDelete(server.id)}
                    className="px-2.5 py-1.5 text-xs font-medium text-slate-400 hover:text-red-400 hover:bg-slate-800 rounded-lg transition-colors"
                  >
                    {tr('servers.delete')}
                  </button>
                </div>
              </div>
            )
          })}
        </div>
      )}

      {confirmDelete && (
        <ConfirmDialog
          title={tr('servers.delete.title')}
          message={tr('servers.delete.message')}
          confirmLabel={tr('servers.delete.confirm')}
          danger
          onConfirm={() => handleDelete(confirmDelete)}
          onCancel={() => setConfirmDelete(null)}
        />
      )}
    </div>
  )
}
