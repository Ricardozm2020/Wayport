import type { Consumer } from '../api'
import type { Range } from '../App'
import { fmtInt, fmtMs } from '../format'
import { useT } from '../i18n'
import { IconInfo } from '../icons'
import { useData } from '../useData'
import { ErrorStatus, Loading } from './common'

export function Consumers({ range, onAuthError }: { range: Range; onAuthError: () => void }) {
  const t = useT()
  const { data, error } = useData<{ data: Consumer[] }>(`/admin/consumers?since=${range}`, onAuthError)
  if (!data) return <Loading error={error} />
  const rows = [...data.data].sort((a, b) => b.stats.calls - a.stats.calls)
  return (
    <>
      <div className="note"><IconInfo />{t('readOnly')}</div>
      <div className="card">
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th>{t('name')}</th><th>{t('key')}</th><th>{t('access')}</th><th>{t('rateLimit')}</th>
                <th className="num">{t('totalCalls')}</th><th className="num">{t('errorRate')}</th><th className="num">{t('p95')}</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((c) => (
                <tr key={c.id}>
                  <td><div className="cell-title">{c.name || c.id}</div><div className="cell-sub mono">{c.id}</div></td>
                  <td className="mono" style={{ color: 'var(--text-2)' }}>sha256:{c.key_fingerprint}…</td>
                  <td>
                    {c.capabilities?.length
                      ? <div className="tags">{c.capabilities.map((id) => <span className="badge mono" key={id}>{id}</span>)}</div>
                      : <span className="cell-sub">{t('allCaps')}</span>}
                  </td>
                  <td>{c.rate_limit_per_minute ? `${fmtInt(c.rate_limit_per_minute)} ${t('perMin')}` : <span className="cell-sub">{t('unlimited')}</span>}</td>
                  <td className="num">{fmtInt(c.stats.calls)}</td>
                  <td className="num"><ErrorStatus rate={c.stats.error_rate} calls={c.stats.calls} /></td>
                  <td className="num">{fmtMs(c.stats.p95_latency_ms)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </>
  )
}
