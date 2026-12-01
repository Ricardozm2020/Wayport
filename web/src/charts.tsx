import { useEffect, useMemo, useRef, useState } from 'react'
import type { Bucket, Stat } from './api'
import { fmtCompact, fmtInt, fmtTime } from './format'
import { useT } from './i18n'

// Single-series bar chart of calls per time bucket, with a hover tooltip.
export function CallsChart({ data, bucketSeconds }: { data: Bucket[]; bucketSeconds: number }) {
  const t = useT()
  const [hover, setHover] = useState<number | null>(null)
  const ref = useRef<HTMLDivElement>(null)
  const [W, setW] = useState(800)
  useEffect(() => {
    const el = ref.current
    if (!el) return
    const ro = new ResizeObserver(([e]) => setW(Math.max(280, Math.round(e.contentRect.width))))
    ro.observe(el)
    return () => ro.disconnect()
  }, [])
  const H = 220, padL = 40, padB = 24, padT = 8
  const max = Math.max(1, ...data.map((d) => d.calls))
  const nice = niceMax(max)
  const ticks = [0, nice / 2, nice]
  const n = Math.max(1, data.length)
  const slot = (W - padL) / n
  const gap = Math.min(2, slot * 0.2)
  const barW = Math.max(1, slot - gap)
  const y = (v: number) => padT + (H - padT - padB) * (1 - v / nice)
  const withDate = bucketSeconds >= 3600 * 6 || data.length > 30
  const labelEvery = Math.ceil(n / Math.max(2, Math.floor(W / 110)))

  return (
    <div className="chart" ref={ref} onMouseLeave={() => setHover(null)}>
      <svg width={W} height={H} viewBox={`0 0 ${W} ${H}`} role="img" aria-label={t('callsOverTime')}>
        <g className="axis">
          {ticks.map((v) => (
            <g key={v}>
              <line className="gridline" x1={padL} x2={W} y1={y(v)} y2={y(v)} />
              <text x={padL - 8} y={y(v) + 4} textAnchor="end">{fmtCompact(v)}</text>
            </g>
          ))}
          {data.map((d, i) =>
            i % labelEvery === 0 ? (
              <text key={d.start} x={padL + i * slot + slot / 2} y={H - 6} textAnchor="middle">
                {fmtTime(d.start, withDate && i % (labelEvery * 2) === 0)}
              </text>
            ) : null,
          )}
        </g>
        {data.map((d, i) => {
          const x = padL + i * slot + gap / 2
          const top = y(d.calls)
          const h = H - padB - top
          const r = Math.min(4, barW / 2, h)
          return (
            <g key={d.start}>
              {d.calls > 0 && (
                <path className={`bar${hover === i ? ' hover' : ''}`} d={topRounded(x, top, barW, h, r)} />
              )}
              <rect className="hit" x={padL + i * slot} y={padT} width={slot} height={H - padT - padB}
                onMouseEnter={() => setHover(i)} />
            </g>
          )
        })}
      </svg>
      {hover !== null && data[hover] && (
        <div className="tooltip" style={{
          left: Math.min(Math.max(padL + hover * slot + slot / 2, 80), W - 80),
          top: y(data[hover].calls),
        }}>
          <div className="t-title">{fmtTime(data[hover].start, true)}</div>
          <div className="t-row"><span><span className="swatch" />{t('totalCalls')}</span><b>{fmtInt(data[hover].calls)}</b></div>
          <div className="t-row"><span>{t('errors')}</span><b>{fmtInt(data[hover].errors)}</b></div>
        </div>
      )}
    </div>
  )
}

function topRounded(x: number, y: number, w: number, h: number, r: number) {
  if (h <= 0) return ''
  return `M${x},${y + h} V${y + r} Q${x},${y} ${x + r},${y} H${x + w - r} Q${x + w},${y} ${x + w},${y + r} V${y + h} Z`
}

function niceMax(v: number) {
  const p = Math.pow(10, Math.floor(Math.log10(v)))
  for (const m of [1, 2, 2.5, 5, 10]) if (m * p >= v) return m * p
  return 10 * p
}

// Horizontal ranking bars, one hue, value labels on the right.
export function RankBars({ items, labels, limit = 6 }: {
  items: Stat[]; labels?: Record<string, string>; limit?: number
}) {
  const t = useT()
  const top = useMemo(() => items.filter((s) => s.calls > 0).slice(0, limit), [items, limit])
  const max = Math.max(1, ...top.map((s) => s.calls))
  if (!top.length) return <div className="empty">{t('noData')}</div>
  return (
    <div className="rank">
      {top.map((s) => (
        <div className="rank-row" key={s.key} title={`${labels?.[s.key] ?? s.key}: ${fmtInt(s.calls)} ${t('totalCalls')}`}>
          <div className="rank-name">{labels?.[s.key] ?? s.key}{labels?.[s.key] && <small className="mono">{s.key}</small>}</div>
          <div className="rank-val">{fmtInt(s.calls)}</div>
          <div className="rank-track"><div className="rank-fill" style={{ width: `${(s.calls / max) * 100}%` }} /></div>
        </div>
      ))}
    </div>
  )
}
