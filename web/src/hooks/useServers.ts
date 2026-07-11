import { useState, useEffect, useCallback } from 'react'
import { Server } from '../types'
import { serversApi } from '../api/client'

export function useServers() {
  const [servers, setServers] = useState<Server[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  const fetchServers = useCallback(async () => {
    try {
      setError(null)
      const data = await serversApi.list()
      setServers(data)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load servers')
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    fetchServers()
  }, [fetchServers])

  return { servers, loading, error, refetch: fetchServers }
}
