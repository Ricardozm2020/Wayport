import { useEffect, useState } from 'react'
import { AuthError, get } from './api'

// Fetches path, refreshes every 30s, and reports auth failures.
export function useData<T>(path: string, onAuthError: () => void) {
  const [data, setData] = useState<T | null>(null)
  const [error, setError] = useState<string | null>(null)
  useEffect(() => {
    let alive = true
    const load = () =>
      get<T>(path)
        .then((d) => { if (alive) { setData(d); setError(null) } })
        .catch((e) => {
          if (!alive) return
          if (e instanceof AuthError) onAuthError()
          else setError(String(e.message ?? e))
        })
    load()
    const id = setInterval(load, 30_000)
    return () => { alive = false; clearInterval(id) }
  }, [path, onAuthError])
  return { data, error }
}
