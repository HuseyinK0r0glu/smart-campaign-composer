import { useEffect, useState } from 'react'
import { Link } from 'react-router'
import { api, type Summary } from '../api'
import { Status } from '../components/Status'
import { num, when } from '../text'
import { useT } from '../i18n'

export function ListPage() {
  const t = useT()
  const [list, setList] = useState<Summary[]>()
  const [error, setError] = useState('')
  const load = () => {
    setError('')
    api.list().then(setList, (e: Error) => setError(e.message))
  }
  useEffect(load, [])
  return (
    <div className="page">
      <h1>{t.campaigns}</h1>
      {error && <div className="notice bad" role="alert"><p>{error}</p><button className="secondary" onClick={load}>{t.tryAgain}</button></div>}
      {!list && !error && <div className="skeleton rows" aria-label={t.loading} />}
      {list?.length === 0 && (
        <div className="notice"><p>{t.noCampaigns}</p><Link to="/" className="secondary">{t.newCampaign}</Link></div>
      )}
      {!!list?.length && (
        <ul className="campaigns">
          {list.map((c) => (
            <li key={c.id}>
              <Link to={`/campaigns/${c.id}`}>
                <span className="campaign-brief">{c.brief}</span>
                <span className="campaign-meta">
                  <Status value={c.status} />
                  {c.total > 0 && <span>{t.sentOf(num(c.sent), num(c.total))}</span>}
                  <time dateTime={c.created_at}>{when(c.created_at)}</time>
                </span>
              </Link>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}
