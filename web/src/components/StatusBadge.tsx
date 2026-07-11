import { useTranslation } from '../i18n/useTranslation'

interface StatusBadgeProps {
  running: boolean
  error?: string
}

export default function StatusBadge({ running, error }: StatusBadgeProps) {
  const { tr } = useTranslation()

  if (error) {
    return (
      <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md text-[11px] font-medium bg-red-500/10 text-red-400 border border-red-500/20">
        {tr('status.error')}
      </span>
    )
  }

  if (running) {
    return (
      <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md text-[11px] font-medium bg-emerald-500/10 text-emerald-400 border border-emerald-500/20">
        {tr('status.connected')}
      </span>
    )
  }

  return (
    <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md text-[11px] font-medium bg-slate-800 text-slate-500 border border-slate-700/50">
      {tr('status.stopped')}
    </span>
  )
}
