import { useCallback, useEffect, useRef, useState } from 'react'
import { api, ApiError, type Campaign, type Channel, type Field, type Text, type Vars } from '../api'
import { channelName, fullDate, LIMITS, localInput, longestLength, nameFallback, num, smsParts, render, sameVersion, VARIABLES, versionKey, versionName, zone } from '../text'
import { EmailPreview, SmsPreview } from './Preview'
import { ChannelIcon } from './Status'
import { useT } from '../i18n'

const SAVE_DELAY = 700
const ALL: Channel[] = ['sms', 'email']
type Edit = { channels: Channel[]; texts: Text[] }

export function Review({ campaign, onChange }: { campaign: Campaign; onChange: (c: Campaign) => void }) {
  const t = useT()
  const [edit, setEdit] = useState<Edit>({ channels: campaign.channels, texts: campaign.texts })
  const [dirty, setDirty] = useState(false)
  const [confirming, setConfirming] = useState<false | 'now' | 'later'>(false)
  const [time, setTime] = useState('') // of the datetime-local input
  const [sending, setSending] = useState(false)
  const [error, setError] = useState<{ text: string; stale?: boolean }>()
  const [person, setPerson] = useState(0)

  // One text is shown at a time, with the people who get it.
  const [shown, setShown] = useState(0)
  const text = edit.texts[shown]!
  const copy = text.language
  const audience = campaign.audience!
  const groupOf = (x: Text) => audience.groups.find((g) => sameVersion(g, x))!
  const group = groupOf(text)
  const people: Vars[] = group.sample.length ? group.sample : [group.longest]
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
        const next = await api.edit(campaign.id, cur.version, sent.channels, sent.texts)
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

  const setField = (f: Field, v: string) => change({ ...edit, texts: edit.texts.map((x) => (x === text ? { ...x, content: { ...x.content, [f]: v } } : x)) })
  const toggle = (ch: Channel) =>
    change({ ...edit, channels: ALL.filter((c) => (c === ch ? !edit.channels.includes(c) : edit.channels.includes(c))) })

  const at = new Date(time)
  const future = at.getTime() > Date.now() // false for an incomplete date too

  // An error of the last attempt would hide the confirmation; a stale page stays one.
  const clearError = () => { if (!error?.stale) setError(undefined) }

  function planLater() {
    const hour = new Date()
    hour.setHours(hour.getHours() + 2, 0, 0, 0)
    if (!future) setTime(localInput(hour))
    setConfirming('later')
  }

  async function approve() {
    if (confirming === 'later' && !future) return
    setSending(true)
    if (await save()) {
      try {
        onChange(await api.approve(campaign.id, latest.current.version, reach, confirming === 'later' ? at : undefined))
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

  const parts = smsParts(render(text.content.sms_body, group.longest, copy))
  const uses = (ch: Channel) => edit.channels.includes(ch)
  const reach: Record<Channel, number> = { sms: uses('sms') ? audience.sms : 0, email: uses('email') ? audience.email : 0 }
  const toGroup: Record<Channel, number> = { sms: group.sms, email: group.email }
  const total = reach.sms + reach.email
  const blocked = !dirty && campaign.issues.some((i) => i.blocking)
  const field = { text, longest: group.longest, campaign, onChange: setField, disabled: sending }

  return (
    <>
      {campaign.start_problem && <div className="notice bad not-started" role="status"><p>{t.startProblems[campaign.start_problem]}</p></div>}
      <div className="stage-head">
        <h2>{t.messages}</h2>
        <label className="person">
          {t.previewAs}
          <select value={person} onChange={(e) => setPerson(+e.target.value)}>
            {people.map((p, i) => <option key={i} value={i}>{p.first_name ? `${p.first_name} ${p.last_name}` : t.nameless}</option>)}
          </select>
        </label>
      </div>

      {edit.texts.length > 1 && (
        <div className="versions" role="group" aria-label={t.versions}>
          {edit.texts.map((x, i) => {
            const g = groupOf(x)
            const broken = campaign.issues.some((is) => is.blocking && sameVersion(is, x))
            return (
              <button key={versionKey(x)} type="button" aria-pressed={i === shown} onClick={() => { setShown(i); setPerson(0) }}>
                <strong>{versionName(x, campaign.language_mode === 'recipient')}</strong>
                <span>{g.sms + g.email === 0 ? t.nobodyGets : ALL.filter(uses).map((ch) => `${num(ch === 'sms' ? g.sms : g.email)} ${channelName(ch)}`).join(' · ')}</span>
                {broken && <em>{t.hasProblem}</em>}
              </button>
            )
          })}
        </div>
      )}

      {ALL.map((ch) => (
        <section className="channel" key={ch} aria-label={channelName(ch)}>
          <label className="channel-toggle">
            <input type="checkbox" role="switch" checked={uses(ch)} disabled={sending || (uses(ch) && edit.channels.length === 1)} onChange={() => toggle(ch)} />
            <h3><ChannelIcon value={ch} />{channelName(ch)}</h3>
            <span>{uses(ch) ? t.toPeople(num(toGroup[ch])) : t.notSent}</span>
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
                {ch === 'sms' ? <SmsPreview text={text.content.sms_body} vars={vars} copy={copy} /> : <EmailPreview content={text.content} vars={vars} copy={copy} />}
              </div>
            </div>
          )}
        </section>
      ))}

      <div className="approve" role="region" aria-label={t.approval}>
        <div aria-live="polite">
          {error ? (
            <p className="error">{error.text} {error.stale && <button className="link" onClick={() => location.reload()}>{t.refresh}</button>}</p>
          ) : confirming === 'now' ? (
            <p><strong>{t.confirm(num(total))}</strong> {t.noUndo}</p>
          ) : confirming ? (
            <div className="when">
              <label>{t.sendingTime}
                <input type="datetime-local" value={time} min={localInput(new Date())} disabled={sending} onChange={(e) => setTime(e.target.value)} />
              </label>
              {future ? <p><strong>{fullDate(at)}</strong> ({zone(at)}). {t.audienceLater}</p> : <p className="error">{t.notPast}</p>}
            </div>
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
            <button className="primary" onClick={approve} disabled={sending || (confirming === 'later' && !future)} autoFocus={confirming === 'now'}>
              {confirming === 'later' ? (sending ? t.scheduling : t.scheduleFor(num(total))) : sending ? t.starting : t.send(num(total))}
            </button>
          </div>
        ) : (
          <div className="actions">
            <button className="secondary" onClick={() => { clearError(); planLater() }} disabled={blocked || total === 0}>{t.schedule}</button>
            <button className="primary" onClick={() => { clearError(); setConfirming('now') }} disabled={blocked || total === 0}>{t.approve}</button>
          </div>
        )}
      </div>
    </>
  )
}

type FieldProps = {
  name: Field; label: string; rows: number; extra?: string; text: Text; longest: Vars; campaign: Campaign; disabled: boolean
  onChange: (f: Field, v: string) => void
}

function TextField({ name, label, rows, extra, text, longest, campaign, disabled, onChange }: FieldProps) {
  const t = useT()
  const box = useRef<HTMLTextAreaElement>(null)
  const copy = text.language
  const value = text.content[name]
  const length = longestLength(value, longest, copy)
  const over = length > LIMITS[name]
  const issues = campaign.texts.find((x) => sameVersion(x, text))?.content[name] === value ? campaign.issues.filter((i) => sameVersion(i, text) && i.field === name) : []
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
