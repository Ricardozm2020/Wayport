// Typed client for the Wayport admin API.

export type Stat = {
  key: string
  calls: number
  errors: number
  error_rate: number
  avg_latency_ms: number
  p95_latency_ms: number
  total_tokens: number
  prompt_tokens: number
  completion_tokens: number
}

export type Capability = {
  id: string
  name: string
  description: string
  owner?: string
  tags?: string[]
  adapter: string
  endpoint: string
  dify_mode?: string
  option_keys: string[]
  input_schema?: Record<string, unknown>
  stats: Stat
}

export type Consumer = {
  id: string
  name: string
  capabilities?: string[]
  rate_limit_per_minute?: number
  key_fingerprint: string
  stats: Stat
}

export type Bucket = { start: string; calls: number; errors: number }

export type Call = {
  time: string
  consumer: string
  capability: string
  adapter: string
  api: string
  duration_ns: number
  ok: boolean
  error?: string
  usage: { total_tokens: number; prompt_tokens: number; completion_tokens: number }
}

export type Summary = {
  since: string
  total_calls: number
  overall: Stat
  by_capability: Stat[]
  by_consumer: Stat[]
}

export type Info = {
  version: string
  started_at: string
  adapters: string[]
  capabilities: number
  consumers: number
}

export class AuthError extends Error {}

const KEY = 'wayport.adminKey'

export function getKey(): string {
  try {
    return sessionStorage.getItem(KEY) ?? ''
  } catch {
    return ''
  }
}

export function setKey(k: string) {
  try {
    if (k) sessionStorage.setItem(KEY, k)
    else sessionStorage.removeItem(KEY)
  } catch {
    /* storage unavailable: key lives for this page only */
  }
  memKey = k
}

let memKey = ''

export async function get<T>(path: string): Promise<T> {
  const key = getKey() || memKey
  const res = await fetch(path, { headers: { Authorization: `Bearer ${key}` } })
  if (res.status === 401) throw new AuthError('unauthorized')
  if (!res.ok) {
    const body = await res.json().catch(() => ({}))
    throw new Error(body?.error?.message ?? `HTTP ${res.status}`)
  }
  return res.json() as Promise<T>
}
