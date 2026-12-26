import { useRef, useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router'
import { useCompose } from '../compose'

const MIN = 10
const MAX = 1000

export function BriefForm({ initial = '', label, submit, examples = [] }: { initial?: string; label: string; submit: string; examples?: string[] }) {
  const [brief, setBrief] = useState(initial)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const box = useRef<HTMLTextAreaElement>(null)
  const { start } = useCompose()
  const navigate = useNavigate()
  const length = [...brief.trim()].length

  async function send(e: FormEvent) {
    e.preventDefault()
    if (busy) return
    if (length < MIN || length > MAX) {
      setError(length < MIN ? 'Describe in a few words who should receive what.' : `The brief can be at most ${MAX} characters.`)
      box.current?.focus()
      return
    }
    setBusy(true)
    setError('')
    try {
      await start(brief, (id) => navigate(`/campaigns/${id}`))
    } catch (err) {
      setError((err as Error).message)
      setBusy(false)
    }
  }

  return (
    <>
      <form className="brief-form" onSubmit={send} noValidate>
        <label htmlFor="brief" className="visually-hidden">{label}</label>
        <textarea
          id="brief" ref={box} rows={4} value={brief} disabled={busy}
          placeholder="For example: Remind users in Istanbul who added a product to their cart in the last 30 days but did not…"
          aria-invalid={!!error} aria-describedby="brief-help"
          onChange={(e) => { setBrief(e.target.value); setError('') }}
          onKeyDown={(e) => { if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) e.currentTarget.form?.requestSubmit() }}
        />
        <div className="brief-foot">
          <p id="brief-help" className={error ? 'error' : undefined} role={error ? 'alert' : undefined}>
            {error || (length > MAX * 0.8 ? `${length} / ${MAX}` : 'Describe the audience, the offer and the tone. Nothing is sent until you approve it.')}
          </p>
          <button className="primary" type="submit" disabled={busy}>{busy ? 'Preparing…' : submit}</button>
        </div>
      </form>
      {examples.length > 0 && (
        <div className="examples">
          <h2>Start from an example</h2>
          <ul>
            {examples.map((x) => (
              <li key={x}><button type="button" onClick={() => { setBrief(x); setError(''); box.current?.focus() }}>{x}</button></li>
            ))}
          </ul>
        </div>
      )}
    </>
  )
}
