import { useTranslation } from '../i18n/useTranslation'

interface TrafficMonitorProps {
  bytesIn: number
  bytesOut: number
  activeConns: number
}

function formatBytes(bytes: number): string {
  if (bytes === 0) return '0 B'
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`
}

export default function TrafficMonitor({ bytesIn, bytesOut, activeConns }: TrafficMonitorProps) {
  const { tr } = useTranslation()

  return (
    <div className="flex items-center gap-5 text-xs font-mono">
      <div className="flex items-center gap-1.5">
        <svg className="w-3 h-3 text-blue-400" fill="none" viewBox="0 0 24 24" stroke="currentColor">
          <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2}
            d="M4 16v2a2 2 0 002 2h12a2 2 0 002-2v-2M7 12l5-5 5 5M12 7v10" />
        </svg>
        <span className="text-slate-300 tabular-nums">{formatBytes(bytesIn)}</span>
        <span className="text-slate-600">↓</span>
      </div>
      <div className="flex items-center gap-1.5">
        <svg className="w-3 h-3 text-emerald-400" fill="none" viewBox="0 0 24 24" stroke="currentColor">
          <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2}
            d="M4 8v2a2 2 0 002 2h12a2 2 0 002-2V8M17 12l-5 5-5-5M12 17V7" />
        </svg>
        <span className="text-slate-300 tabular-nums">{formatBytes(bytesOut)}</span>
        <span className="text-slate-600">↑</span>
      </div>
      <div className="flex items-center gap-1 text-slate-500">
        <span>{activeConns}</span>
        <span>{tr('common.conn')}</span>
      </div>
    </div>
  )
}
