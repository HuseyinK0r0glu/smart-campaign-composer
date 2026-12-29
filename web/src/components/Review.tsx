import { useCallback, useEffect, useRef, useState } from 'react'
import { api, ApiError, type Campaign, type Channel, type Content, type Field, type Vars } from '../api'
import { channelName, LIMITS, longestLength, nameFallback, num, smsParts, render, VARIABLES } from '../text'
import { EmailPreview, SmsPreview } from './Preview'
import { ChannelIcon } from './Status'
import { useT } from '../i18n'

const SAVE_DELAY = 700
const ALL: Channel[] = ['sms', 'email']
type Edit = { channels: Channel[]; content: Content }

export function Review({ campaign, onChange }: { campaign: Campaign; onChange: (c: Campaign) => void }) {
  const t = useT()
  const [edit, setEdit] = useState<Edit>({ channels: campaign.channels, content: campaign.content })
  const [dirty, setDirty] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const [sending, setSending] = useState(false)
  const [error, setError] = useState<{ text: string; stale?: boolean }>()
  const [person, setPerson] = useState(0)

  const copy = campaign.analysis?.language ?? 'en'
  const audience = campaign.audience!
  const people: Vars[] = audience.sample?.length ? audience.sample : [audience.longest]
  const vars = people[person] ?? people[0]!

  // Saves run one at a time: each needs the version the previous one returned.
  const latest = useRef({ edit, version: campaign.version, saved: edit })
  const queue = useRef<Promise<boolean>>(Promise.resolve(true))
  const alive = useRef(true)
  useEffect(() => {
    alive.current = true
    return () => { alive.current = false }
  }, [])

  const save = useCallback((): Promise<boolean> => {
    queue.current = queue.current.then(async () => {
      const cur = latest.current
      const sent = cur.edit
      if (sent === cur.saved) return true
      try {
        const next = await api.edit(campaign.id, cur.version, sent.channels, sent.content)
        cur.version = next.version
        cur.saved = sent
        if (alive.current) {
          onChange(next)
          setDirty(cur.edit !== sent)
          setError(undefined)
        }
        return true
      } catch (e) {
        if (alive.current) setError({ text: (e as Error).message, stale: e instanceof ApiError && e.status === 409 })
        return false
      }
    })
    return queue.current
  }, [campaign.id, onChange])

  function change(next: Edit) {
    latest.current.edit = next
    setEdit(next)
    setDirty(true)
    setConfirming(false)
  }
  useEffect(() => {
    if (!dirty) return
    const t = setTimeout(save, SAVE_DELAY)
    return () => clearTimeout(t)
  }, [edit, dirty, save])

  const setField = (f: Field, v: string) => change({ ...edit, content: { ...edit.content, [f]: v } })
  const toggle = (ch: Channel) =>
    change({ ...edit, channels: ALL.filter((c) => (c === ch ? !edit.channels.includes(c) : edit.channels.includes(c))) })

  async function approve() {
    setSending(true)
    if (await save()) {
      try {
        onChange(await api.approve(campaign.id, latest.current.version, reach))
        return
      } catch (e) {
        const err = e as ApiError
        // A changed audience is not a stale page: show the new numbers and let the marketer decide again.
        if (err.reach) await api.get(campaign.id).then(onChange, () => undefined)
        setError({ text: err.message, stale: err.status === 409 && !err.reach })
      }
    }
    setSending(false)
    setConfirming(false)
  }

  const parts = smsParts(render(edit.content.sms_body, audience.longest, copy))
  const uses = (ch: Channel) => edit.channels.includes(ch)
  const reach: Record<Channel, number> = { sms: uses('sms') ? audience.sms : 0, email: uses('email') ? audience.email : 0 }
  const total = reach.sms + reach.email
  const blocked = !dirty && campaign.issues.some((i) => i.blocking)
  const field = { edit, longest: audience.longest, campaign, onChange: setField, disabled: sending }

  return (
    <>
      <div className="stage-head">
        <h2>{t.messages}</h2>
        <label className="person">
          {t.previewAs}
          <select value={person} onChange={(e) => setPerson(+e.target.value)}>
            {people.map((p, i) => <option key={i} value={i}>{p.first_name ? `${p.first_name} ${p.last_name}` : t.nameless}</option>)}
          </select>
        </label>
      </div>

      {ALL.map((ch) => (
        <section className="channel" key={ch} aria-label={channelName(ch)}>
          <label className="channel-toggle">
            <input type="checkbox" role="switch" checked={uses(ch)} disabled={sending || (uses(ch) && edit.channels.length === 1)} onChange={() => toggle(ch)} />
            <h3><ChannelIcon value={ch} />{channelName(ch)}</h3>
            <span>{uses(ch) ? t.toPeople(num(reach[ch])) : t.notSent}</span>
          </label>
          {uses(ch) && (
            <div className="editor">
              <div className="fields">
                {ch === 'sms' ? (
                  <TextField {...field} name="sms_body" label={t.smsText} rows={5} extra={
                    parts > 1
                      ? t.parts(parts) : undefined} />
                ) : (
                  <>
                    <TextField {...field} name="email_subject" label={t.subject} rows={1} />
                    <TextField {...field} name="email_body" label={t.body} rows={9} />
                  </>
                )}
              </div>
              <div className="preview" aria-label={t.previewOf(channelName(ch))}>
                {ch === 'sms' ? <SmsPreview text={edit.content.sms_body} vars={vars} copy={copy} /> : <EmailPreview content={edit.content} vars={vars} copy={copy} />}
              </div>
            </div>
          )}
        </section>
      ))}

      <div className="approve" role="region" aria-label={t.approval}>
        <div aria-live="polite">
          {error ? (
            <p className="error">{error.text} {error.stale && <button className="link" onClick={() => location.reload()}>{t.refresh}</button>}</p>
          ) : confirming ? (
            <p><strong>{t.confirm(num(total))}</strong> {t.noUndo}</p>
          ) : blocked ? (
            <p>{t.fixFirst}</p>
          ) : total === 0 ? (
            <p>{t.nobody}</p>
          ) : (
            <p><strong>{t.count(num(total))}</strong>{ALL.filter(uses).map((ch) => ` · ${num(reach[ch])} ${channelName(ch)}`).join('')}
              <span className="saved">{dirty ? t.saving : campaign.version > 1 ? t.saved : ''}</span></p>
          )}
        </div>
        {confirming ? (
          <div className="actions">
            <button className="secondary" onClick={() => setConfirming(false)} disabled={sending}>{t.cancel}</button>
            <button className="primary" onClick={approve} disabled={sending} autoFocus>{sending ? t.starting : t.send(num(total))}</button>
          </div>
        ) : (
          <button className="primary" onClick={() => { if (!error?.stale) setError(undefined); setConfirming(true) }} disabled={blocked || total === 0}>{t.approve}</button>
        )}
      </div>
    </>
  )
}

type FieldProps = {
  name: Field; label: string; rows: number; extra?: string; edit: Edit; longest: Vars; campaign: Campaign; disabled: boolean
  onChange: (f: Field, v: string) => void
}

function TextField({ name, label, rows, extra, edit, longest, campaign, disabled, onChange }: FieldProps) {
  const t = useT()
  const box = useRef<HTMLTextAreaElement>(null)
  const copy = campaign.analysis?.language ?? 'en'
  const value = edit.content[name]
  const length = longestLength(value, longest, copy)
  const over = length > LIMITS[name]
  const issues = campaign.content[name] === value ? campaign.issues.filter((i) => i.field === name) : []
  const personalized = render(value, longest, copy) !== value

  function insert(variable: string) {
    const el = box.current!
    const token = `{{${variable}}}`
    const at = el.selectionStart + token.length
    onChange(name, value.slice(0, el.selectionStart) + token + value.slice(el.selectionEnd))
    requestAnimationFrame(() => { el.focus(); el.setSelectionRange(at, at) })
  }

  return (
    <div className="field">
      <div className="field-head">
        <label htmlFor={name}>{label}</label>
        <span className={over ? 'count over' : 'count'}>{num(length)} / {num(LIMITS[name])}</span>
      </div>
      <textarea
        id={name} ref={box} rows={rows} value={value} disabled={disabled} aria-invalid={over || issues.some((i) => i.blocking)} aria-describedby={`${name}-help`}
        onChange={(e) => onChange(name, name === 'email_subject' ? e.target.value.replace(/\n/g, ' ') : e.target.value)}
      />
      <div className="insert">
        <span>{t.insert}</span>
        {VARIABLES.map((v) => <button type="button" key={v} disabled={disabled} onClick={() => insert(v)} aria-label={t.insertInto(t.variables[v], label)}>{t.variables[v]}</button>)}
      </div>
      <div id={`${name}-help`} className="help">
        {issues.map((i) => <p key={i.message} className={i.blocking ? 'error' : 'warn'}>{i.message}</p>)}
        {over && issues.length === 0 && <p className="error">{t.over(num(length - LIMITS[name]))}</p>}
        {personalized && name !== 'email_body' && <p>{t.longest}{longest.first_name === nameFallback(copy) ? t.fallback(nameFallback(copy)) : ''}.</p>}
        {extra && <p>{extra}</p>}
      </div>
    </div>
  )
}
