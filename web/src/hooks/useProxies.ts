import { useState, useEffect, useCallback } from 'react'
import { ProxyConfig } from '../types'
import { proxiesApi } from '../api/client'

export function useProxies() {
  const [proxies, setProxies] = useState<ProxyConfig[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  const fetchProxies = useCallback(async () => {
    try {
      setError(null)
      const data = await proxiesApi.list()
      setProxies(data)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load proxies')
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    fetchProxies()
  }, [fetchProxies])

  return { proxies, loading, error, refetch: fetchProxies }
}
