import { useCallback, useEffect, useRef, useState } from 'react'
import { api, ApiError, type Campaign, type Channel, type Content, type Field, type Vars } from '../api'
import { channelName, LIMITS, longestLength, NAME_FALLBACK, num, smsParts, render, VARIABLES } from '../text'
import { EmailPreview, SmsPreview } from './Preview'

const SAVE_DELAY = 700
const ALL: Channel[] = ['sms', 'email']
type Edit = { channels: Channel[]; content: Content }

export function Review({ campaign, onChange }: { campaign: Campaign; onChange: (c: Campaign) => void }) {
  const [edit, setEdit] = useState<Edit>({ channels: campaign.channels, content: campaign.content })
  const [dirty, setDirty] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const [sending, setSending] = useState(false)
  const [error, setError] = useState<{ text: string; stale?: boolean }>()
  const [person, setPerson] = useState(0)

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
        onChange(await api.approve(campaign.id, latest.current.version))
        return
      } catch (e) {
        const err = e as ApiError
        setError({ text: err.message, stale: err.status === 409 })
      }
    }
    setSending(false)
    setConfirming(false)
  }

  const uses = (ch: Channel) => edit.channels.includes(ch)
  const reach: Record<Channel, number> = { sms: uses('sms') ? audience.sms : 0, email: uses('email') ? audience.email : 0 }
  const total = reach.sms + reach.email
  const blocked = !dirty && campaign.issues.some((i) => i.blocking)
  const field = { edit, longest: audience.longest, campaign, onChange: setField, disabled: sending }

  return (
    <>
      <div className="stage-head">
        <h2>Messages</h2>
        <label className="person">
          Preview as
          <select value={person} onChange={(e) => setPerson(+e.target.value)}>
            {people.map((p, i) => <option key={i} value={i}>{p.first_name ? `${p.first_name} ${p.last_name}` : 'User without a name'}</option>)}
          </select>
        </label>
      </div>

      {ALL.map((ch) => (
        <section className="channel" key={ch} aria-label={channelName[ch]}>
          <label className="channel-toggle">
            <input type="checkbox" role="switch" checked={uses(ch)} disabled={sending || (uses(ch) && edit.channels.length === 1)} onChange={() => toggle(ch)} />
            <h3>{channelName[ch]}</h3>
            <span>{uses(ch) ? `To ${num(reach[ch])} people` : 'Will not be sent'}</span>
          </label>
          {uses(ch) && (
            <div className="editor">
              <div className="fields">
                {ch === 'sms' ? (
                  <TextField {...field} name="sms_body" label="SMS text" rows={5} extra={
                    smsParts(render(edit.content.sms_body, audience.longest)) > 1
                      ? `Carriers may bill this as ${smsParts(render(edit.content.sms_body, audience.longest))} parts because of its length or non-GSM characters such as ş and ğ, which names can contain.` : undefined} />
                ) : (
                  <>
                    <TextField {...field} name="email_subject" label="Subject" rows={1} />
                    <TextField {...field} name="email_body" label="Body" rows={9} />
                  </>
                )}
              </div>
              <div className="preview" aria-label={`${channelName[ch]} preview`}>
                {ch === 'sms' ? <SmsPreview text={edit.content.sms_body} vars={vars} /> : <EmailPreview content={edit.content} vars={vars} />}
              </div>
            </div>
          )}
        </section>
      ))}

      <div className="approve" role="region" aria-label="Approval">
        <div aria-live="polite">
          {error ? (
            <p className="error">{error.text} {error.stale && <button className="link" onClick={() => location.reload()}>Refresh the page</button>}</p>
          ) : confirming ? (
            <p><strong>{num(total)} messages will start sending immediately.</strong> This cannot be undone.</p>
          ) : blocked ? (
            <p>Fix the marked problems before approving.</p>
          ) : total === 0 ? (
            <p>Nobody has consented to the selected channel.</p>
          ) : (
            <p><strong>{num(total)} messages</strong>{ALL.filter(uses).map((ch) => ` · ${num(reach[ch])} ${channelName[ch]}`).join('')}
              <span className="saved">{dirty ? 'Saving…' : campaign.version > 1 ? 'Changes saved' : ''}</span></p>
          )}
        </div>
        {confirming ? (
          <div className="actions">
            <button className="secondary" onClick={() => setConfirming(false)} disabled={sending}>Cancel</button>
            <button className="primary" onClick={approve} disabled={sending} autoFocus>{sending ? 'Starting…' : `Send ${num(total)} messages`}</button>
          </div>
        ) : (
          <button className="primary" onClick={() => setConfirming(true)} disabled={blocked || total === 0}>Approve and send</button>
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
  const box = useRef<HTMLTextAreaElement>(null)
  const value = edit.content[name]
  const length = longestLength(value, longest)
  const over = length > LIMITS[name]
  const issues = campaign.content[name] === value ? campaign.issues.filter((i) => i.field === name) : []
  const personalized = render(value, longest) !== value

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
        <span>Insert:</span>
        {VARIABLES.map((v) => <button type="button" key={v.key} disabled={disabled} onClick={() => insert(v.key)} aria-label={`Insert ${v.label} into ${label}`}>{v.label}</button>)}
      </div>
      <div id={`${name}-help`} className="help">
        {issues.map((i) => <p key={i.message} className={i.blocking ? 'error' : 'warn'}>{i.message}</p>)}
        {over && issues.length === 0 && <p className="error">{num(length - LIMITS[name])} characters over the limit.</p>}
        {personalized && name !== 'email_body' && <p>Length is counted with the longest value in the audience{longest.first_name === NAME_FALLBACK ? ` (people without a name get “${NAME_FALLBACK}”)` : ''}.</p>}
        {extra && <p>{extra}</p>}
      </div>
    </div>
  )
}
