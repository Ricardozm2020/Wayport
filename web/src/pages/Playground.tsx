import { useEffect, useRef, useState, type FormEvent } from 'react'
import type { Capability } from '../api'
import { useT } from '../i18n'
import { IconPlay } from '../icons'
import { operations, type Operation, type Protocol } from '../protocols'
import { useData } from '../useData'
import { Loading } from './common'

const protocols: Protocol[] = ['OpenAI', 'REST', 'Dify', 'A2A']
const pretty = (value: unknown) => JSON.stringify(value, null, 2)

export function Playground({ initialId, onAuthError }: { initialId: string | null; onAuthError: () => void }) {
  const t = useT()
  const { data, error } = useData<{ data: Capability[] }>('/admin/capabilities', onAuthError)
  const [selected, setSelected] = useState(initialId)
  const [chosen, setChosen] = useState<Protocol>('OpenAI')
  const [clientKey, setClientKey] = useState('')
  if (!data) return <Loading error={error} />
  const cap = selected ? data.data.find((c) => c.id === selected) : data.data[0]
  const protocol = chosen === 'Dify' && !cap?.dify_mode ? 'OpenAI' : chosen

  return <>
    <section className="card play-config">
      <label className="play-field">{t('capability')}
        <select value={cap?.id ?? ''} onChange={(e) => setSelected(e.target.value)}>
          {!cap && <option value="">{t(data.data.length ? 'unknownCapability' : 'noCapabilities')}</option>}
          {data.data.map((c) => <option key={c.id} value={c.id}>{c.name ? c.name + ' · ' : ''}{c.id}</option>)}
        </select>
      </label>
      <label className="play-field">{t('clientKey')}
        <input type="password" form="protocol-request" required autoComplete="off" value={clientKey} onChange={(e) => setClientKey(e.target.value)}
          aria-describedby="key-hint" placeholder={t('pasteClientKey')} />
        <small id="key-hint">{t('clientKeyHint')}</small>
      </label>
    </section>
    {cap && <>
      <div className="play-protocols" role="group" aria-label={t('protocol')}>
        {protocols.filter((p) => p !== 'Dify' || cap.dify_mode).map((p) => <button type="button" key={p}
          aria-pressed={protocol === p} onClick={() => setChosen(p)}>{p}</button>)}
      </div>
      <ProtocolPanel key={cap.id + '/' + protocol} cap={cap} protocol={protocol} clientKey={clientKey} />
    </>}
  </>
}

function ProtocolPanel({ cap, protocol, clientKey }: { cap: Capability; protocol: Protocol; clientKey: string }) {
  const t = useT()
  const choices = operations(cap, protocol)
  const [selected, setSelected] = useState(choices[0].label)
  const op = choices.find((item) => item.label === selected) ?? choices[0]
  return <section className="card play-panel">
    <label className="play-field play-operation">{t('operation')}
      <select value={op.label} onChange={(e) => setSelected(choices.find((item) => item.label === e.target.value)!.label)}>
        {choices.map((item) => <option key={item.label} value={item.label}>{t(item.label)}</option>)}
      </select>
    </label>
    <RequestForm key={op.label} op={op} cap={cap} protocol={protocol} clientKey={clientKey}/>
  </section>
}

function jsonObject(text: string): Record<string, unknown> | undefined {
  try {
    const value: unknown = JSON.parse(text)
    if (value && typeof value === 'object' && !Array.isArray(value)) return value as Record<string, unknown>
  } catch { /* The editor can contain an unfinished draft. */ }
}

type ResponseInfo = { status: number; headers: [string, string][] }

function RequestForm({ op, cap, protocol, clientKey }: { op: Operation; cap: Capability; protocol: Protocol; clientKey: string }) {
  const t = useT()
  const [body, setBody] = useState(op.body ? pretty(op.body) : '')
  const [streaming, setStreaming] = useState(false)
  const [query, setQuery] = useState(op.query ?? '')
  const [resource, setResource] = useState('')
  const [session, setSession] = useState('')
  const [info, setInfo] = useState<ResponseInfo>()
  const [output, setOutput] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [elapsed, setElapsed] = useState<number>()
  const active = useRef<AbortController | null>(null)
  useEffect(() => () => { active.current?.abort(); active.current = null }, [])
  const search = new URLSearchParams(query).toString()
  const path = op.path.replace('{id}', () => resource ? encodeURIComponent(resource) : '{id}') + (search ? '?' + search : '')
  const method = op.body ? 'POST' : 'GET'
  const draft = op.body && jsonObject(body)
  const manualMode = !!(op.streamField && draft && Object.prototype.hasOwnProperty.call(draft, op.streamField))
  const stream = manualMode ? (op.streamField === 'stream' ? draft?.stream === true : draft?.response_mode === 'streaming') : streaming
  // Preserve raw JSON tokens (including integers outside the JavaScript safe range).
  let wireBody = body
  if (op.streamField && draft && !manualMode) {
    const comma = Object.keys(draft).length ? ',' : ''
    const value = op.streamField === 'stream' ? stream : stream ? 'streaming' : 'blocking'
    wireBody = body.trimEnd().slice(0, -1).trimEnd() + comma + '\n  "' + op.streamField + '": ' + JSON.stringify(value) + '\n}'
  }
  const hint = op.label === 'stopTask' ? 'stopHint' : op.body ? 'upstreamWrite' : protocol === 'Dify' ? 'upstreamRead' : 'localRead'

  async function send(e: FormEvent) {
    e.preventDefault()
    if (active.current) return
    setInfo(undefined); setOutput(''); setError(''); setElapsed(undefined)
    if (op.body && !draft) { setError(t('badJson')); return }
    if (op.resource && (!resource.trim() || ['.', '..'].includes(resource) || resource.includes('/'))) {
      setError(t('invalidResource')); return
    }
    const controller = new AbortController()
    active.current = controller
    setBusy(true)
    const start = performance.now()
    try {
      const headers: Record<string, string> = { Authorization: 'Bearer ' + clientKey.trim() }
      if (op.body) headers['Content-Type'] = 'application/json'
      if (op.sessionHeader && session.trim()) headers['X-Wayport-Session'] = session.trim()
      const res = await fetch(path, { method, headers, body: op.body ? wireBody : undefined, signal: controller.signal, redirect: 'error', cache: 'no-store' })
      const responseHeaders: [string, string][] = []
      res.headers.forEach((value, key) => responseHeaders.push([key, value]))
      setInfo({ status: res.status, headers: responseHeaders })
      if (res.headers.get('content-type')?.toLowerCase().includes('text/event-stream') && res.body) {
        const reader = res.body.getReader()
        const decoder = new TextDecoder()
        while (true) {
          const { done, value } = await reader.read()
          const chunk = decoder.decode(value, { stream: !done })
          if (chunk) setOutput((prev) => prev + chunk)
          if (done) break
        }
      } else {
        setOutput(await res.text())
      }
    } catch (err) {
      if (active.current === controller) setError(controller.signal.aborted ? t('stopped') : String(err))
    } finally {
      if (active.current === controller) {
        active.current = null
        setBusy(false)
        setElapsed(Math.round(performance.now() - start))
      }
    }
  }

  return <div className="play-workbench">
    <form id="protocol-request" onSubmit={send} className="play-request">
      <div className="play-request-head">
        <h2>{t('request')}</h2>
        <div className="play-actions">
          <button type="submit" className="btn-primary" disabled={busy}><IconPlay />{t('send')}</button>
          {busy && <button type="button" className="icon-btn" onClick={() => active.current?.abort()}>{t('cancelRead')}</button>}
        </div>
      </div>
      <div className="play-route"><b>{method}</b><code>{path}</code></div>
      <p className="play-hint">{t(hint)} {protocol === 'A2A' && t('a2aHint')}</p>
      {op.resource && <label className="play-field">{t(op.resource)}
        <input required value={resource} onChange={(e) => setResource(e.target.value)} disabled={busy} />
      </label>}
      {op.query !== undefined && <label className="play-field">{t('queryString')}
        <input className="mono" value={query} onChange={(e) => setQuery(e.target.value)} disabled={busy} />
      </label>}
      {op.sessionHeader && <label className="play-field">{t('sessionHeader')}
        <input className="mono" value={session} onChange={(e) => setSession(e.target.value)} disabled={busy} />
      </label>}
      {op.body && <label className="play-field">{t('jsonBody')}
        <textarea spellCheck={false} value={body} onChange={(e) => setBody(e.target.value)} disabled={busy} />
      </label>}
      {op.body && cap.dify_mode && op.label !== 'stopTask' &&
        <p className="play-hint">{t('inputsHint')}</p>}
      {op.streamField && <label className="play-stream">
        <input type="checkbox" checked={stream} disabled={busy || manualMode} onChange={(e) => setStreaming(e.target.checked)} />{t('streaming')}
      </label>}
      {manualMode && <p className="play-hint">{t('modeInJson')} <code>{op.streamField}</code></p>}
      {op.streamField && draft && <details><summary>{t('wireBody')}</summary><pre>{wireBody}</pre></details>}

    </form>
    <section className="play-response">
      <h2>{t('response')}</h2>
      <div className="play-meta" role="status">
        {info && <strong>HTTP {info.status}</strong>}
        {busy && t(info ? 'receiving' : 'pending')}
        {elapsed !== undefined && <span>{elapsed} ms</span>}
      </div>
      {error && <p className="err" role="alert">{error}</p>}
      {info && <details><summary>{t('responseHeaders')}</summary><pre>{info.headers.map(([k, v]) => k + ': ' + v).join('\n')}</pre></details>}
      {info && <pre className="play-output">{output}</pre>}
      {!info && !busy && !error && <p className="play-hint">{t('emptyResponse')}</p>}
    </section>
  </div>
}
