import { useCallback, useEffect, useState } from 'react'
import { api, type Message } from '../api'
import { channelName, messageStatuses } from '../text'

const PAGE = 50
const filters = messageStatuses.filter((s) => s.key !== 'retrying')
const label = (m: Message) => (m.status === 'queued' && m.attempts > 0 ? 'Will retry' : messageStatuses.find((s) => s.key === m.status)!.label)

export function Recipients({ id, active }: { id: string; active: boolean }) {
  const [status, setStatus] = useState('')
  const [page, setPage] = useState(0)
  const [rows, setRows] = useState<Message[]>()
  const [error, setError] = useState('')
  const [busy, setBusy] = useState('')

  const load = useCallback(async () => {
    try {
      setRows(await api.messages(id, status, page))
      setError('')
    } catch (e) {
      setError((e as Error).message)
    }
  }, [id, status, page])

  useEffect(() => {
    void load()
    if (!active) return
    const t = setInterval(load, 2000)
    return () => clearInterval(t)
  }, [load, active])

  async function withdraw(m: Message) {
    setBusy(m.id)
    try {
      await api.setConsent(m.user_id, m.channel, false)
      await load()
    } catch (e) {
      setError((e as Error).message)
    }
    setBusy('')
  }

  return (
    <section className="recipients">
      <div className="stage-head">
        <h2>Recipients</h2>
        <label className="person">
          Status
          <select value={status} onChange={(e) => { setStatus(e.target.value); setPage(0) }}>
            <option value="">All</option>
            {filters.map((s) => <option key={s.key} value={s.key}>{s.label}</option>)}
          </select>
        </label>
      </div>
      {error && <p className="error" role="alert">{error}</p>}
      {rows?.length === 0 && <p className="hint">No messages with this status.</p>}
      {!!rows?.length && (
        <div className="table-wrap" tabIndex={0} role="region" aria-label="Recipient table">
          <table>
            <thead><tr><th>Recipient</th><th>Channel</th><th>Status</th><th className="n">Attempts</th><th>Consent</th></tr></thead>
            <tbody>
              {rows.map((m) => (
                <tr key={m.id}>
                  <td>{m.name}<small>{m.recipient}</small></td>
                  <td>{channelName[m.channel]}</td>
                  <td><span className={`dot k-${m.status}`} />{label(m)}{m.error && m.error !== label(m) && <small>{m.error}</small>}</td>
                  <td className="n">{m.attempts}</td>
                  <td>{m.consent
                    ? <button className="link" disabled={busy === m.id} onClick={() => withdraw(m)} aria-label={`Withdraw ${channelName[m.channel]} consent for ${m.name}`}>Withdraw</button>
                    : 'None'}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {(page > 0 || rows?.length === PAGE) && (
        <div className="pager">
          <button className="secondary" disabled={page === 0} onClick={() => setPage(page - 1)}>Previous</button>
          <span>Page {page + 1}</span>
          <button className="secondary" disabled={rows?.length !== PAGE} onClick={() => setPage(page + 1)}>Next</button>
        </div>
      )}
    </section>
  )
}
