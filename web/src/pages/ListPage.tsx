import { useEffect, useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { api, campaignStatuses, type CampaignList, type CampaignSort, type CampaignStatus, type Summary } from '../api'
import { Icon } from '../components/Icon'
import { Status, StatusIcon } from '../components/Status'
import { num, when } from '../text'
import { useT } from '../i18n'

const columns: CampaignSort[] = ['brief', 'status', 'messages', 'date']
const refreshInterval = 2000
const scheduledInterval = 10_000

export function ListPage() {
  const t = useT()
  // The address holds the filters, so back, reload and a shared link keep them.
  const [params, setParams] = useSearchParams()
  const query = params.toString()
  const [list, setList] = useState<CampaignList>()
  const [error, setError] = useState('')
  const [attempt, setAttempt] = useState(0)
  const has = (...s: CampaignStatus[]) => list?.campaigns.some((c) => s.includes(c.status))
  const interval = has('sending', 'composing') ? refreshInterval : has('scheduled') ? scheduledInterval : 0

  useEffect(() => {
    let current = true
    const load = () => api.list(query).then(
      (l) => { if (current) { setList(l); setError('') } },
      (e: Error) => { if (current) setError(e.message) },
    )
    void load()
    const timer = interval ? setInterval(load, interval) : undefined
    return () => { current = false; clearInterval(timer) }
  }, [query, attempt, interval])

  const set = (changes: Record<string, string>) => {
    const next = new URLSearchParams(params)
    next.delete('page')
    for (const [k, v] of Object.entries(changes)) v ? next.set(k, v) : next.delete(k)
    setParams(next, { replace: true })
  }

  const status = params.get('status') ?? ''
  const sort = columns.find((c) => c === params.get('sort')) ?? 'date'
  const ascending = params.get('order') === 'asc'
  const page = Math.max(0, Number(params.get('page')) || 0)
  const filtered = !!(status || params.get('q') || params.get('days'))
  const all = Object.values(list?.counts ?? {}).reduce((a, b) => a + b, 0)
  const matching = status ? (list?.counts[status] ?? 0) : all
  // First click: newest, largest, A to Z, or what needs attention.
  const sortBy = (c: CampaignSort) =>
    set({ sort: c, order: c === sort ? (ascending ? 'desc' : 'asc') : c === 'brief' || c === 'status' ? 'asc' : 'desc' })

  return (
    <>
      <div className="band">
        <div className="band-inner">
          <h1>{t.campaigns}</h1>
          <Link to="/" className="secondary light">{t.newCampaign}<Icon><path d="M7 17L17 7M9 7h8v8" /></Icon></Link>
        </div>
      </div>
      <div className="page list-page">
        <section className="list-panel" aria-label={t.campaigns}>
          <div className="filters">
            <div className="chips" role="group" aria-label={t.filterStatus}>
              <button aria-pressed={!status} onClick={() => set({ status: '' })}>{t.all}<span>{num(all)}</span></button>
              {campaignStatuses.filter((s) => list?.counts[s] || s === status).map((s) => (
                <button key={s} aria-pressed={s === status} onClick={() => set({ status: s === status ? '' : s })}>
                  <StatusIcon value={s} />{t.status[s]}<span>{num(list?.counts[s] ?? 0)}</span>
                </button>
              ))}
            </div>
            <input type="search" placeholder={t.search} aria-label={t.search} value={params.get('q') ?? ''} onChange={(e) => set({ q: e.target.value })} />
            <select aria-label={t.period} value={params.get('days') ?? ''} onChange={(e) => set({ days: e.target.value })}>
              {t.periods.map(([days, name]) => <option key={days} value={days}>{name}</option>)}
            </select>
          </div>

          {error && <div className="notice bad" role="alert"><p>{error}</p><button className="secondary" onClick={() => setAttempt(attempt + 1)}>{t.tryAgain}</button></div>}
          {!list && !error && <div className="skeleton rows" role="status" aria-label={t.loading} />}
          {list?.campaigns.length === 0 && (
            <div className="notice">
              <p>{filtered || page ? t.noMatches : t.noCampaigns}</p>
              {filtered || page ? <button className="secondary" onClick={() => setParams({}, { replace: true })}>{t.clearFilters}</button> : <Link to="/" className="secondary">{t.newCampaign}</Link>}
            </div>
          )}
          {!!list?.campaigns.length && (
            <table className="campaigns">
              <thead>
                <tr>
                  {columns.map((c) => (
                    <th key={c} scope="col" className={`col-${c}`} aria-sort={c !== sort ? 'none' : ascending ? 'ascending' : 'descending'}>
                      <button onClick={() => sortBy(c)}>
                        {t.listColumns[c]}
                        <Icon>{c !== sort ? <path d="M8 10l4-4 4 4M8 14l4 4 4-4" /> : ascending ? <path d="M12 19V5M6 11l6-6 6 6" /> : <path d="M12 5v14M6 13l6 6 6-6" />}</Icon>
                      </button>
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>{list.campaigns.map((c) => <Row key={c.id} campaign={c} />)}</tbody>
            </table>
          )}
          {list && matching > list.page_size && (
            <nav className="pager" aria-label={t.pages}>
              <button className="secondary" disabled={!page} onClick={() => set({ page: page > 1 ? String(page - 1) : '' })}>{t.previous}</button>
              <span>{t.page(page + 1)}</span>
              <button className="secondary" disabled={(page + 1) * list.page_size >= matching} onClick={() => set({ page: String(page + 1) })}>{t.next}</button>
            </nav>
          )}
        </section>
      </div>
    </>
  )
}

function Row({ campaign: c }: { campaign: Summary }) {
  const t = useT()
  return (
    <tr>
      <td className="col-brief"><Link to={`/campaigns/${c.id}`}>{c.brief}</Link></td>
      <td className="col-status"><Status value={c.status} />{c.status === 'scheduled' && c.scheduled_at && <small><time dateTime={c.scheduled_at}>{when(c.scheduled_at)}</time></small>}</td>
      <td className="col-messages">
        {c.total > 0 ? t.sentOf(num(c.sent), num(c.total)) : <span className="none">{t.nothingSent}</span>}
        {c.status === 'sending' && <div className="track"><div style={{ width: `${(100 * c.sent) / c.total}%` }} /></div>}
      </td>
      <td className="col-date"><time dateTime={c.created_at}>{when(c.created_at)}</time></td>
    </tr>
  )
}
