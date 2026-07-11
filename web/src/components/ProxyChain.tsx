import { useServers } from '../hooks/useServers'
import { Server } from '../types'
import { useTranslation } from '../i18n/useTranslation'

interface ProxyChainProps {
  hops: { serverId: string }[]
  running: boolean
  localPort: number
}

export default function ProxyChain({ hops, running, localPort }: ProxyChainProps) {
  const { tr } = useTranslation()
  const { servers } = useServers()
  const getServer = (id: string): Server | undefined => servers.find((s) => s.id === id)

  return (
    <div className="flex items-center gap-1.5">
      {/* Local node */}
      <div className="flex flex-col items-center">
        <div className="w-9 h-9 rounded-lg bg-slate-800 border border-slate-700 flex items-center justify-center">
          <svg className="w-4 h-4 text-slate-400" fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={1.5}
              d="M9 17.25v1.007a3 3 0 01-.879 2.122L7.5 21h9l-.621-.621A3 3 0 0115 18.257V17.25m6-12V15a2.25 2.25 0 01-2.25 2.25H5.25A2.25 2.25 0 013 15V5.25A2.25 2.25 0 015.25 3h13.5A2.25 2.25 0 0121 5.25z" />
          </svg>
        </div>
        <span className="text-[10px] text-slate-600 mt-0.5 font-mono">:{localPort}</span>
      </div>

      {hops.map((hop, i) => {
        const server = getServer(hop.serverId)
        return (
          <div key={i} className="flex items-center">
            {/* Line */}
            <div className={`w-6 h-px ${running ? 'bg-emerald-500/60' : 'bg-slate-700'}`}>
              {running && <div className="w-full h-full bg-emerald-400 animate-flow" />}
            </div>
            {/* Server node */}
            <div className="flex flex-col items-center">
              <div className={`w-9 h-9 rounded-lg border flex items-center justify-center transition-colors ${
                running ? 'bg-emerald-500/10 border-emerald-500/30' : 'bg-slate-800 border-slate-700'
              }`}>
                <svg className={`w-4 h-4 ${running ? 'text-emerald-400' : 'text-slate-500'}`}
                  fill="none" viewBox="0 0 24 24" stroke="currentColor">
                  <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={1.5}
                    d="M5.25 14.25h13.5m-13.5 0a3 3 0 01-3-3m3 3a3 3 0 100 6h13.5a3 3 0 100-6m-16.5-3a3 3 0 013-3h13.5a3 3 0 013 3m-19.5 0a4.5 4.5 0 01.9-2.7L5.737 5.1a3.375 3.375 0 012.7-1.35h7.126c1.062 0 2.062.5 2.7 1.35l2.587 3.45a4.5 4.5 0 01.9 2.7m0 0a3 3 0 01-3 3m0 3h.008v.008h-.008v-.008zm0-6h.008v.008h-.008v-.008zm-3 6h.008v.008h-.008v-.008zm0-6h.008v.008h-.008v-.008z" />
                </svg>
              </div>
              <span className="text-[10px] text-slate-500 mt-0.5 max-w-[56px] truncate text-center">
                {server?.name || '?'}
              </span>
            </div>
          </div>
        )
      })}

      {/* Final line to internet */}
      <div className={`w-6 h-px ${running ? 'bg-emerald-500/60' : 'bg-slate-700'}`}>
        {running && <div className="w-full h-full bg-emerald-400 animate-flow" />}
      </div>

      {/* Internet node */}
      <div className="flex flex-col items-center">
        <div className={`w-9 h-9 rounded-lg border flex items-center justify-center transition-colors ${
          running ? 'bg-emerald-500/10 border-emerald-500/30' : 'bg-slate-800 border-slate-700'
        }`}>
          <svg className={`w-4 h-4 ${running ? 'text-emerald-400' : 'text-slate-500'}`}
            fill="none" viewBox="0 0 24 24" stroke="currentColor">
            <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={1.5}
              d="M12 21a9.004 9.004 0 008.716-6.747M12 21a9.004 9.004 0 01-8.716-6.747M12 21c2.485 0 4.5-4.03 4.5-9S14.485 3 12 3m0 18c-2.485 0-4.5-4.03-4.5-9S9.515 3 12 3m0 0a8.997 8.997 0 017.843 4.582M12 3a8.997 8.997 0 00-7.843 4.582m15.686 0A11.953 11.953 0 0112 10.5c-2.998 0-5.74-1.1-7.843-2.918m15.686 0A8.959 8.959 0 0121 12c0 .778-.099 1.533-.284 2.253m0 0A17.919 17.919 0 0112 16.5c-3.162 0-6.133-.815-8.716-2.247m0 0A9.015 9.015 0 013 12c0-1.605.42-3.113 1.157-4.418" />
          </svg>
        </div>
        <span className="text-[10px] text-slate-600 mt-0.5">{tr('common.internet')}</span>
      </div>
    </div>
  )
}
