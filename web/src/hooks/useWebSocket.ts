import { useEffect, useRef, useState, useCallback } from 'react'
import { ProxyStatus } from '../types'
import { getToken } from '../api/client'

export function useWebSocket() {
  const [statuses, setStatuses] = useState<ProxyStatus[]>([])
  const [connected, setConnected] = useState(false)
  const wsRef = useRef<WebSocket | null>(null)

  const connect = useCallback(() => {
    const token = getToken()
    if (!token) return

    const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
    const wsUrl = `${protocol}//${window.location.host}/ws?token=${token}`

    const ws = new WebSocket(wsUrl)
    wsRef.current = ws

    ws.onopen = () => setConnected(true)
    ws.onclose = () => setConnected(false)
    ws.onerror = () => setConnected(false)
    ws.onmessage = (event) => {
      try {
        const data = JSON.parse(event.data) as ProxyStatus[]
        setStatuses(data)
      } catch {
        // ignore parse errors
      }
    }
  }, [])

  useEffect(() => {
    connect()
    const interval = setInterval(() => {
      if (wsRef.current?.readyState !== WebSocket.OPEN && getToken()) {
        connect()
      }
    }, 5000)
    return () => {
      clearInterval(interval)
      wsRef.current?.close()
    }
  }, [connect])

  return { statuses, connected }
}
