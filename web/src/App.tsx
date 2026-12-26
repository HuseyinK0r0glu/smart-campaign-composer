import { useEffect, useState } from 'react'
import { Link, NavLink, Route, Routes, useLocation } from 'react-router'
import { api } from './api'
import { ComposeProvider } from './compose'
import { CampaignPage } from './pages/CampaignPage'
import { ListPage } from './pages/ListPage'
import { NewPage } from './pages/NewPage'

export function App() {
  const { pathname } = useLocation()
  useEffect(() => window.scrollTo(0, 0), [pathname])
  return (
    <ComposeProvider>
      <a className="skip" href="#main">Skip to content</a>
      <header className="topbar">
        <Link to="/" className="brand">Campaign Composer</Link>
        <nav aria-label="Main menu">
          <NavLink to="/" end>New campaign</NavLink>
          <NavLink to="/campaigns">Campaigns</NavLink>
        </nav>
        <ModelTag />
      </header>
      <main id="main" tabIndex={-1}>
        <Routes>
          <Route path="/" element={<NewPage />} />
          <Route path="/campaigns" element={<ListPage />} />
          <Route path="/campaigns/:id" element={<CampaignPage />} />
          <Route path="*" element={<div className="page"><h1>Page not found</h1><p><Link to="/">Start a new campaign</Link></p></div>} />
        </Routes>
      </main>
    </ComposeProvider>
  )
}

function ModelTag() {
  const [meta, setMeta] = useState<{ llm: string; mock: boolean }>()
  useEffect(() => {
    api.meta().then(setMeta, () => undefined)
  }, [])
  if (!meta) return null
  return (
    <span className="model" title={meta.mock ? 'ANTHROPIC_API_KEY is not set; the texts come from a rule-based stand-in.' : undefined}>
      {meta.mock ? 'Running on the mock LLM' : meta.llm}
    </span>
  )
}
