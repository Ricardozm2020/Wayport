import { useCallback, useEffect, useState } from 'react'
import { AuthError, get, getKey, setKey, type Info } from './api'
import { detectLang, LangContext, useT, type Key, type Lang } from './i18n'
import { IconCalls, IconCaps, IconConsumers, IconMoon, IconPlay, IconOverview, IconSun, Logo } from './icons'
import { Overview } from './pages/Overview'
import { Capabilities } from './pages/Capabilities'
import { Consumers } from './pages/Consumers'
import { Playground } from './pages/Playground'
import { Calls } from './pages/Calls'

export type Range = '1h' | '24h' | '168h'
type Page = 'overview' | 'capabilities' | 'consumers' | 'calls' | 'playground'
const pages: { id: Page; label: Key; icon: () => JSX.Element }[] = [
  { id: 'overview', label: 'overview', icon: IconOverview },
  { id: 'capabilities', label: 'capabilities', icon: IconCaps },
  { id: 'playground', label: 'playground', icon: IconPlay },
  { id: 'consumers', label: 'consumers', icon: IconConsumers },
  { id: 'calls', label: 'calls', icon: IconCalls },
]

function routeFromHash() {
  const [path, search] = location.hash.replace(/^#\/?/, '').split('?')
  return { page: pages.find((p) => p.id === path)?.id ?? 'overview', capability: new URLSearchParams(search).get('capability') }
}

function initialTheme(): 'light' | 'dark' {
  try {
    const s = localStorage.getItem('wayport.theme')
    if (s === 'light' || s === 'dark') return s
  } catch { /* ignore */ }
  return matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
}

export default function App() {
  const [lang, setLang] = useState<Lang>(detectLang)
  const [theme, setTheme] = useState(initialTheme)
  const [authed, setAuthed] = useState<boolean | null>(null)
  const [info, setInfo] = useState<Info | null>(null)

  useEffect(() => {
    document.documentElement.dataset.theme = theme
    try { localStorage.setItem('wayport.theme', theme) } catch { /* ignore */ }
  }, [theme])
  useEffect(() => {
    document.documentElement.lang = lang === 'zh' ? 'zh-CN' : 'en'
    try { localStorage.setItem('wayport.lang', lang) } catch { /* ignore */ }
  }, [lang])

  const check = useCallback(async () => {
    try {
      setInfo(await get<Info>('/admin/info'))
      setAuthed(true)
    } catch (e) {
      setAuthed(e instanceof AuthError ? false : true)
    }
  }, [])
  useEffect(() => { check() }, [check])

  const onAuthError = useCallback(() => setAuthed(false), [])

  return (
    <LangContext.Provider value={lang}>
      {authed === null ? null : authed ? (
        <Shell info={info} theme={theme} setTheme={setTheme} lang={lang} setLang={setLang}
          onSignOut={() => { setKey(''); setAuthed(false) }} onAuthError={onAuthError} />
      ) : (
        <Login onDone={check} />
      )}
    </LangContext.Provider>
  )
}

function Login({ onDone }: { onDone: () => void }) {
  const t = useT()
  const [value, setValue] = useState(getKey())
  const [bad, setBad] = useState(false)
  return (
    <div className="login">
      <form className="card" onSubmit={async (e) => {
        e.preventDefault()
        setKey(value.trim())
        try { await get('/admin/info'); setBad(false); onDone() } catch { setBad(true) }
      }}>
        <div className="brand" style={{ padding: 0 }}><Logo /><div>Wayport<small>Agent capability gateway</small></div></div>
        <label htmlFor="key" style={{ fontWeight: 560 }}>{t('adminKey')}</label>
        <input id="key" type="password" autoFocus value={value} onChange={(e) => setValue(e.target.value)} />
        <div className="cell-sub">{t('signInHint')}</div>
        {bad && <div className="err">{t('badKey')}</div>}
        <button className="btn-primary" type="submit">{t('signIn')}</button>
      </form>
    </div>
  )
}

function Shell(props: {
  info: Info | null; theme: 'light' | 'dark'; setTheme: (t: 'light' | 'dark') => void
  lang: Lang; setLang: (l: Lang) => void; onSignOut: () => void; onAuthError: () => void
}) {
  const t = useT()
  const [{ page, capability }, setRoute] = useState(routeFromHash)
  const [range, setRange] = useState<Range>('24h')
  useEffect(() => {
    const on = () => setRoute(routeFromHash())
    addEventListener('hashchange', on)
    return () => removeEventListener('hashchange', on)
  }, [])
  const current = pages.find((p) => p.id === page)!

  return (
    <div className="shell">
      <aside className="sidebar">
        <div className="brand"><Logo /><div>Wayport<small>Agent capability gateway</small></div></div>
        {pages.map((p) => (
          <a key={p.id} href={`#/${p.id}`} className={`nav-item${p.id === page ? ' active' : ''}`}>
            <p.icon />{t(p.label)}
          </a>
        ))}
        <div className="sidebar-foot">
          {props.info && <span>{t('version')} {props.info.version}</span>}
          <button className="link-btn" style={{ textAlign: 'left' }} onClick={props.onSignOut}>{t('signOut')}</button>
        </div>
      </aside>
      <main className="main">
        <header className="topbar">
          <h1>{t(current.label)}</h1>
          <div className="topbar-tools">
            {page !== 'calls' && page !== 'playground' && (
              <div className="seg" role="group" aria-label={t('range')}>
                {(['1h', '24h', '168h'] as Range[]).map((r) => (
                  <button key={r} className={r === range ? 'on' : ''} onClick={() => setRange(r)}>
                    {t(r === '1h' ? 'last1h' : r === '24h' ? 'last24h' : 'last7d')}
                  </button>
                ))}
              </div>
            )}
            <button className="icon-btn" onClick={() => props.setLang(props.lang === 'en' ? 'zh' : 'en')}>
              {props.lang === 'en' ? '中文' : 'EN'}
            </button>
            <button className="icon-btn" aria-label={t('theme')}
              onClick={() => props.setTheme(props.theme === 'dark' ? 'light' : 'dark')}>
              {props.theme === 'dark' ? <IconSun /> : <IconMoon />}
            </button>
          </div>
        </header>
        <div className="content">
          {page === 'overview' && <Overview range={range} onAuthError={props.onAuthError} />}
          {page === 'capabilities' && <Capabilities range={range} onAuthError={props.onAuthError} />}
          {page === 'consumers' && <Consumers range={range} onAuthError={props.onAuthError} />}
          {page === 'playground' && <Playground key={capability} initialId={capability} onAuthError={props.onAuthError} />}
          {page === 'calls' && <Calls onAuthError={props.onAuthError} />}
        </div>
      </main>
    </div>
  )
}
