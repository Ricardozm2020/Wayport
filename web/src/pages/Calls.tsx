import type { Call } from '../api'
import { fmtInt, fmtMs, fmtTime } from '../format'
import { useT } from '../i18n'
import { useData } from '../useData'
import { Loading } from './common'

export function Calls({ onAuthError }: { onAuthError: () => void }) {
  const t = useT()
  const { data, error } = useData<{ data: Call[] }>('/admin/calls?limit=100', onAuthError)
  if (!data) return <Loading error={error} />
  if (!data.data.length) return <div className="card"><div className="empty">{t('noData')}</div></div>
  return (
    <div className="card">
      <div className="table-wrap">
        <table>
          <thead>
            <tr>
              <th>{t('time')}</th><th>{t('capability')}</th><th>{t('consumer')}</th><th>{t('api')}</th>
              <th>{t('status')}</th><th className="num">{t('latency')}</th><th className="num">{t('tokens')}</th>
            </tr>
          </thead>
          <tbody>
            {data.data.map((c, i) => (
              <tr key={i}>
                <td style={{ whiteSpace: 'nowrap' }}>{fmtTime(c.time, true)}</td>
                <td className="mono">{c.capability}</td>
                <td className="mono">{c.consumer}</td>
                <td><span className="badge">{c.api}</span></td>
                <td>
                  <span className={`status ${c.ok ? 'good' : 'critical'}`}><span className="dot" aria-hidden />{t(c.ok ? 'ok' : 'failed')}</span>
                  {c.error && <div className="err-text" title={c.error}>{c.error}</div>}
                </td>
                <td className="num">{fmtMs(c.duration_ns / 1e6)}</td>
                <td className="num">{fmtInt(c.usage.prompt_tokens + c.usage.completion_tokens)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  )
}
