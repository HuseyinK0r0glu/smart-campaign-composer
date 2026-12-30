import { useEffect, useState } from 'react'
import { Link, NavLink, Route, Routes, useLocation } from 'react-router'
import { api } from './api'
import { ComposeProvider } from './compose'
import { CampaignPage } from './pages/CampaignPage'
import { ListPage } from './pages/ListPage'
import { NewPage } from './pages/NewPage'
import { languages, setLang, useLang, useT } from './i18n'

export function App() {
  const t = useT()
  const { pathname } = useLocation()
  // The braces matter: newer Chrome returns a promise from scrollTo, and React would call it as a cleanup.
  useEffect(() => { window.scrollTo(0, 0) }, [pathname])
  return (
    <ComposeProvider>
      <a className="skip" href="#main">{t.skip}</a>
      <header className="topbar">
        <Link to="/" className="brand">Campaign Composer</Link>
        <nav aria-label={t.menu}>
          <NavLink to="/" end>{t.newCampaign}</NavLink>
          <NavLink to="/campaigns">{t.campaigns}</NavLink>
        </nav>
        <ModelTag />
        <LanguageSwitch />
      </header>
      <main id="main" tabIndex={-1}>
        <Routes>
          <Route path="/" element={<NewPage />} />
          <Route path="/campaigns" element={<ListPage />} />
          <Route path="/campaigns/:id" element={<CampaignPage />} />
          <Route path="*" element={<div className="page"><h1>{t.notFound}</h1><p><Link to="/">{t.startNew}</Link></p></div>} />
        </Routes>
      </main>
    </ComposeProvider>
  )
}

function LanguageSwitch() {
  const t = useT()
  const lang = useLang()
  return (
    <div className="language" role="group" aria-label={t.language}>
      {languages.map((l) => (
        <button key={l.key} type="button" lang={l.key} aria-pressed={lang === l.key} aria-label={l.name} title={l.name} onClick={() => setLang(l.key)}>
          {l.key.toUpperCase()}
        </button>
      ))}
    </div>
  )
}

function ModelTag() {
  const t = useT()
  const [meta, setMeta] = useState<{ llm: string; mock: boolean }>()
  useEffect(() => {
    api.meta().then(setMeta, () => undefined)
  }, [])
  if (!meta) return null
  return (
    <span className="model" title={meta.mock ? t.mockHint : undefined}>
      {meta.mock ? t.mock : meta.llm}
    </span>
  )
}
