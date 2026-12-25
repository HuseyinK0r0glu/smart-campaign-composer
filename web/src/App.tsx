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
      <a className="skip" href="#main">İçeriğe geç</a>
      <header className="topbar">
        <Link to="/" className="brand">Campaign Composer</Link>
        <nav aria-label="Ana menü">
          <NavLink to="/" end>Yeni kampanya</NavLink>
          <NavLink to="/kampanyalar">Kampanyalar</NavLink>
        </nav>
        <ModelTag />
      </header>
      <main id="main" tabIndex={-1}>
        <Routes>
          <Route path="/" element={<NewPage />} />
          <Route path="/kampanyalar" element={<ListPage />} />
          <Route path="/kampanyalar/:id" element={<CampaignPage />} />
          <Route path="*" element={<div className="page"><h1>Sayfa bulunamadı</h1><p><Link to="/">Yeni kampanyaya dön</Link></p></div>} />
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
    <span className="model" title={meta.mock ? 'ANTHROPIC_API_KEY tanımlı değil; metinler kural tabanlı bir taklitten geliyor.' : undefined}>
      {meta.mock ? 'Mock LLM ile çalışıyor' : meta.llm}
    </span>
  )
}
