import { Fragment, useState } from 'react'
import type { Capability } from '../api'
import type { Range } from '../App'
import { fmtCompact, fmtInt, fmtMs } from '../format'
import { useT } from '../i18n'
import { IconInfo } from '../icons'
import { useData } from '../useData'
import { ErrorStatus, Loading } from './common'

export function Capabilities({ range, onAuthError }: { range: Range; onAuthError: () => void }) {
  const t = useT()
  const { data, error } = useData<{ data: Capability[] }>(`/admin/capabilities?since=${range}`, onAuthError)
  const [open, setOpen] = useState<string | null>(null)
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
                <th>{t('name')}</th><th>{t('adapter')}</th><th>{t('owner')}</th><th>{t('tags')}</th>
                <th className="num">{t('totalCalls')}</th><th className="num">{t('errorRate')}</th>
                <th className="num">{t('p95')}</th><th className="num">{t('tokens')}</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((c) => (
                <Fragment key={c.id}>
                  <tr className="clickable" onClick={() => setOpen(open === c.id ? null : c.id)} aria-expanded={open === c.id}>
                    <td>
                      <div className="cell-title">{c.name || c.id}</div>
                      <div className="cell-sub mono">{c.id}</div>
                      <a className="test-link" href={`#/playground?capability=${encodeURIComponent(c.id)}`}
                        onClick={(e) => e.stopPropagation()}>{t('testCapability')}</a>
                    </td>
                    <td><span className="badge adapter">{c.adapter}</span></td>
                    <td>{c.owner ?? '–'}</td>
                    <td><div className="tags">{(c.tags ?? []).map((tag) => <span className="badge" key={tag}>{tag}</span>)}</div></td>
                    <td className="num">{fmtInt(c.stats.calls)}</td>
                    <td className="num"><ErrorStatus rate={c.stats.error_rate} calls={c.stats.calls} /></td>
                    <td className="num">{fmtMs(c.stats.p95_latency_ms)}</td>
                    <td className="num">{fmtCompact(c.stats.total_tokens)}</td>
                  </tr>
                  {open === c.id && (
                    <tr className="detail">
                      <td colSpan={8}>
                        <dl className="detail-grid">
                          <dt>{t('description')}</dt><dd>{c.description || '–'}</dd>
                          <dt>{t('endpoint')}</dt><dd className="mono">{c.endpoint || '–'}</dd>
                          <dt>{t('options')}</dt><dd className="mono">{c.option_keys.length ? c.option_keys.join(', ') : '–'}</dd>
                          <dt>{t('callWith')}</dt>
                          <dd className="mono">
                            POST /v1/chat/completions (model: "{c.id}")<br />
                            POST /v1/capabilities/{c.id}/invoke<br />
                            GET /a2a/{c.id}/.well-known/agent-card.json
                          </dd>
                        </dl>
                      </td>
                    </tr>
                  )}
                </Fragment>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </>
  )
}
