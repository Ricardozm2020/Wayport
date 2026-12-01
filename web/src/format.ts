export const fmtInt = (n: number) => n.toLocaleString('en-US')

export function fmtPct(r: number) {
  if (r === 0) return '0%'
  if (r < 0.001) return '<0.1%'
  return `${(r * 100).toFixed(r < 0.1 ? 1 : 0)}%`
}

export function fmtMs(ms: number) {
  if (!ms) return '–'
  if (ms < 1000) return `${Math.round(ms)} ms`
  return `${(ms / 1000).toFixed(ms < 10_000 ? 1 : 0)} s`
}

export function fmtCompact(n: number) {
  if (n < 1000) return String(n)
  if (n < 1_000_000) return `${(n / 1000).toFixed(n < 10_000 ? 1 : 0)}k`
  return `${(n / 1_000_000).toFixed(1)}M`
}

export function fmtTime(iso: string, withDate = false) {
  const d = new Date(iso)
  const hm = d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hour12: false })
  if (!withDate) return hm
  return `${d.toLocaleDateString([], { month: 'short', day: 'numeric' })} ${hm}`
}

// Error-rate thresholds for status chips.
export function errorLevel(r: number, calls: number): 'good' | 'warning' | 'critical' | 'none' {
  if (!calls) return 'none'
  if (r >= 0.1) return 'critical'
  if (r >= 0.03) return 'warning'
  return 'good'
}
