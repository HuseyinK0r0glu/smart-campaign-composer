import { useCallback, useEffect, useState } from 'react'
import { api, type Message } from '../api'
import { channelName, messageError, messageStatuses, versionName } from '../text'
import { useT } from '../i18n'

const PAGE = 50
const filters = messageStatuses.filter((s) => s !== 'retrying')

export function Recipients({ id, active }: { id: string; active: boolean }) {
  const t = useT()
  const label = (m: Message) => t.messageStatus[m.status === 'queued' && m.attempts > 0 ? 'retrying' : m.status]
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
        <h2>{t.recipients}</h2>
        <label className="person">
          {t.statusLabel}
          <select value={status} onChange={(e) => { setStatus(e.target.value); setPage(0) }}>
            <option value="">{t.all}</option>
            {filters.map((s) => <option key={s} value={s}>{t.messageStatus[s]}</option>)}
          </select>
        </label>
      </div>
      {error && <p className="error" role="alert">{error}</p>}
      {rows?.length === 0 && <p className="hint">{t.noMessages}</p>}
      {!!rows?.length && (
        <div className="table-wrap" tabIndex={0} role="region" aria-label={t.recipientTable}>
          <table>
            <thead><tr>{t.columns.map((c, i) => <th key={c} className={i === 3 ? 'n' : undefined}>{c}</th>)}</tr></thead>
            <tbody>
              {rows.map((m) => (
                <tr key={m.id}>
                  <td>{m.name}<small>{m.recipient}</small></td>
                  <td>{channelName(m.channel)}<small>{versionName(m, true)}</small></td>
                  <td><span className={`dot k-${m.status}`} />{label(m)}{m.error && messageError(m.error) !== label(m) && <small>{messageError(m.error)}</small>}</td>
                  <td className="n">{m.attempts}</td>
                  <td>{m.consent
                    ? <button className="quiet" disabled={busy === m.id} onClick={() => withdraw(m)} aria-label={t.withdrawFor(m.name, channelName(m.channel))}>{t.withdraw}</button>
                    : t.none}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {(page > 0 || rows?.length === PAGE) && (
        <div className="pager">
          <button className="secondary" disabled={page === 0} onClick={() => setPage(page - 1)}>{t.previous}</button>
          <span>{t.page(page + 1)}</span>
          <button className="secondary" disabled={rows?.length !== PAGE} onClick={() => setPage(page + 1)}>{t.next}</button>
        </div>
      )}
    </section>
  )
}
