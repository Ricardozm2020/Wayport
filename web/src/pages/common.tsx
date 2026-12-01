import { errorLevel, fmtPct } from '../format'
import { useT } from '../i18n'

export function ErrorStatus({ rate, calls }: { rate: number; calls: number }) {
  const lvl = errorLevel(rate, calls)
  return (
    <span className={`status ${lvl}`}>
      <span className="dot" aria-hidden />
      {calls ? fmtPct(rate) : '–'}
    </span>
  )
}

export function Loading({ error }: { error?: string | null }) {
  return <div className="empty">{error ?? '…'}</div>
}

export function HealthLabel({ rate, calls }: { rate: number; calls: number }) {
  const t = useT()
  const lvl = errorLevel(rate, calls)
  if (lvl === 'none') return <span className="status none"><span className="dot" aria-hidden />–</span>
  return (
    <span className={`status ${lvl}`}>
      <span className="dot" aria-hidden />
      {t(lvl === 'good' ? 'healthy' : lvl === 'warning' ? 'elevated' : 'high')}
    </span>
  )
}
