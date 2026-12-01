import { useMemo, useState } from 'react'
import type { Bucket, Capability, Consumer, Summary } from '../api'
import type { Range } from '../App'
import { CallsChart, RankBars } from '../charts'
import { fmtInt, fmtMs, fmtPct, fmtTime } from '../format'
import { useT } from '../i18n'
import { useData } from '../useData'
import { HealthLabel, Loading } from './common'

export function Overview({ range, onAuthError }: { range: Range; onAuthError: () => void }) {
  const t = useT()
  const sum = useData<Summary>(`/admin/usage?since=${range}`, onAuthError)
  const ts = useData<{ bucket_seconds: number; data: Bucket[] }>(`/admin/usage/timeseries?since=${range}`, onAuthError)
  const caps = useData<{ data: Capability[] }>(`/admin/capabilities?since=${range}`, onAuthError)
  const cons = useData<{ data: Consumer[] }>(`/admin/consumers?since=${range}`, onAuthError)
  const [asTable, setAsTable] = useState(false)

  const names = useMemo(() => Object.fromEntries((caps.data?.data ?? []).map((c) => [c.id, c.name || c.id])), [caps.data])
  const consumerNames = useMemo(() => Object.fromEntries((cons.data?.data ?? []).map((c) => [c.id, c.name || c.id])), [cons.data])
  if (!sum.data || !ts.data || !caps.data) return <Loading error={sum.error ?? ts.error ?? caps.error} />

  const o = sum.data.overall
  const all = caps.data.data
  const active = all.filter((c) => c.stats.calls > 0).length
  const idle = all.filter((c) => c.stats.calls === 0)

  return (
    <>
      <div className="grid-4">
        <div className="card kpi">
          <div className="kpi-label">{t('totalCalls')}</div>
          <div className="kpi-value">{fmtInt(o.calls)}</div>
          <div className="kpi-sub">{fmtInt(o.prompt_tokens + o.completion_tokens)} {t('tokens')}</div>
        </div>
        <div className="card kpi">
          <div className="kpi-label">{t('errorRate')}</div>
          <div className="kpi-value">{o.calls ? fmtPct(o.error_rate) : '–'}</div>
          <div className="kpi-sub"><HealthLabel rate={o.error_rate} calls={o.calls} /> · {fmtInt(o.errors)} {t('errors')}</div>
        </div>
        <div className="card kpi">
          <div className="kpi-label">{t('p95')}</div>
          <div className="kpi-value">{fmtMs(o.p95_latency_ms)}</div>
          <div className="kpi-sub">avg {fmtMs(o.avg_latency_ms)}</div>
        </div>
        <div className="card kpi">
          <div className="kpi-label">{t('active')}</div>
          <div className="kpi-value">{active}<span style={{ color: 'var(--text-3)', fontWeight: 500, fontSize: 20 }}> / {all.length}</span></div>
          <div className="kpi-sub">{idle.length} {t('idle').toLowerCase()}</div>
        </div>
      </div>

      <div className="card">
        <div className="card-head">
          <h2>{t('callsOverTime')}</h2>
          <button className="link-btn" onClick={() => setAsTable(!asTable)}>{t(asTable ? 'showChart' : 'showTable')}</button>
        </div>
        <div className="card-body">
          {asTable ? (
            <div className="table-wrap" style={{ maxHeight: 260, overflowY: 'auto' }}>
              <table>
                <thead><tr><th>{t('bucketStart')}</th><th className="num">{t('totalCalls')}</th><th className="num">{t('errors')}</th></tr></thead>
                <tbody>{ts.data.data.map((b) => (
                  <tr key={b.start}><td>{fmtTime(b.start, true)}</td><td className="num">{fmtInt(b.calls)}</td><td className="num">{fmtInt(b.errors)}</td></tr>
                ))}</tbody>
              </table>
            </div>
          ) : (
            <CallsChart data={ts.data.data} bucketSeconds={ts.data.bucket_seconds} />
          )}
        </div>
      </div>

      <div className="grid-3-1">
        <div className="grid-2">
          <div className="card">
            <div className="card-head"><h2>{t('topCaps')}</h2></div>
            <div className="card-body"><RankBars items={sum.data.by_capability} labels={names} /></div>
          </div>
          <div className="card">
            <div className="card-head"><h2>{t('topConsumers')}</h2></div>
            <div className="card-body"><RankBars items={sum.data.by_consumer} labels={consumerNames} /></div>
          </div>
        </div>
        <div className="card">
          <div className="card-head"><h2>{t('idle')}</h2></div>
          <div className="card-body">
            {idle.length === 0 ? <div className="empty">{t('idleNone')}</div> : (
              <div className="idle-list">
                {idle.map((c) => (
                  <div className="idle-item" key={c.id}>
                    <div><div className="cell-title">{c.name || c.id}</div><div className="cell-sub">{c.owner ?? ''}</div></div>
                    <span className="badge adapter">{c.adapter}</span>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      </div>
    </>
  )
}
