import { useRef, useState, type FormEvent } from 'react'
import { useNavigate } from 'react-router'
import type { LanguageMode } from '../api'
import { useCompose } from '../compose'
import { useT } from '../i18n'

const MIN = 10
const MAX = 1000
const modes: LanguageMode[] = ['single', 'recipient']

export function BriefForm({ initial = '', label, submit, examples = [], initialMode = 'single', initialTest = false }: { initialTest?: boolean; initial?: string; initialMode?: LanguageMode; label: string; submit: string; examples?: string[] }) {
  const t = useT()
  const [brief, setBrief] = useState(initial)
  const [mode, setMode] = useState(initialMode)
  const [test, setTest] = useState(initialTest)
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
      setError(length < MIN ? t.briefShort : t.briefLong(MAX))
      box.current?.focus()
      return
    }
    setBusy(true)
    setError('')
    try {
      await start({ brief, language_mode: mode, ab_test: test }, (id) => navigate(`/campaigns/${id}`))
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
          placeholder={t.placeholder}
          aria-invalid={!!error} aria-describedby="brief-help"
          onChange={(e) => { setBrief(e.target.value); setError('') }}
          onKeyDown={(e) => { if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) e.currentTarget.form?.requestSubmit() }}
        />
        <div className="brief-options">
          <fieldset disabled={busy}>
            <legend>{t.languageMode}</legend>
            {modes.map((m) => (
              <label key={m}><input type="radio" name="language-mode" checked={mode === m} onChange={() => setMode(m)} />{t.languageModes[m]}</label>
            ))}
          </fieldset>
          <label><input type="checkbox" checked={test} disabled={busy} onChange={(e) => setTest(e.target.checked)} />{t.abTest}</label>
        </div>
        <div className="brief-foot">
          <p id="brief-help" className={error ? 'error' : undefined} role={error ? 'alert' : undefined}>
            {error || (length > MAX * 0.8 ? `${length} / ${MAX}` : t.briefHelp)}
          </p>
          <button className="primary" type="submit" disabled={busy}>{busy ? t.preparing : submit}</button>
        </div>
      </form>
      {examples.length > 0 && (
        <div className="examples">
          <h2>{t.examplesTitle}</h2>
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
