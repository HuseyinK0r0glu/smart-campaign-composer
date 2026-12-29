import { Fragment, useEffect, useRef, useState } from 'react'
import type { Campaign, Channel, MessageStatus, Progress } from '../api'
import { messageStatuses, channelName, num } from '../text'
import { DotField } from './DotField'
import { RateChart } from './RateChart'
import { Recipients } from './Recipients'
import { ChannelIcon } from './Status'
import { useT } from '../i18n'

const ALWAYS: MessageStatus[] = ['sent', 'queued']

const problemKeys = ['throttled', 'error', 'no_answer', 'rejected'] as const

const sum = (o: Partial<Record<string, number>> = {}) => Object.values(o).reduce<number>((a, b) => a + (b ?? 0), 0)

export function Delivery({ campaign, onFinished }: { campaign: Campaign; onFinished: () => void }) {
  const t = useT()
  const [p, setP] = useState<Progress>()
  const [online, setOnline] = useState(true)
  const finished = useRef(onFinished)
  finished.current = onFinished
  const wasSending = campaign.status === 'sending'

  useEffect(() => {
    const source = new EventSource(`/api/campaigns/${campaign.id}/progress`)
    source.addEventListener('progress', (e) => {
      const next = JSON.parse((e as MessageEvent<string>).data) as Progress
      setP(next)
      setOnline(true)
      if (next.status !== 'sending') {
        source.close() // otherwise the browser reconnects to a finished stream
        if (wasSending) finished.current()
      }
    })
    source.onerror = () => setOnline(false) // EventSource reconnects by itself
    return () => source.close()
  }, [campaign.id, wasSending])

  if (!p) return <div className="delivery"><div className="skeleton lines tall" aria-label={t.loading} /></div>

  const channels = campaign.channels
  const total = channels.reduce((a, ch) => a + sum(p.counts[ch]), 0)
  const sent = channels.reduce((a, ch) => a + (p.counts[ch]?.sent ?? 0), 0)
  const problems = problemKeys.filter((k) => p.problems[k])

  return (
    <div className="delivery">
      <div className="field-panel">
        <h2 aria-live={p.status === 'sending' ? 'off' : 'polite'}>
          {t.progress(num(sent), num(total))}
        </h2>
        {!online && <p className="offline" role="status">{t.reconnecting}</p>}
        <div className={`channels channels-${channels.length}`}>
          {channels.map((ch) => <ChannelProgress key={ch} channel={ch} p={p} />)}
        </div>
        {problems.length > 0 && (
          <ul className="problems">{problems.map((k) => <li key={k}><strong>{num(p.problems[k]!)}</strong> {t.problems[k]}</li>)}</ul>
        )}
      </div>
      <details className="sent-content">
        <summary>{t.approved}</summary>
        <ApprovedTexts campaign={campaign} />
      </details>
      <Recipients id={campaign.id} active={p.status === 'sending'} />
    </div>
  )
}

export function ApprovedTexts({ campaign }: { campaign: Campaign }) {
  const t = useT()
  return campaign.texts.map(({ language, content }) => {
    const name = campaign.texts.length > 1 ? ` · ${t.languages[language]}` : ''
    return (
      <Fragment key={language}>
        {campaign.channels.includes('sms') && <><h3>SMS{name}</h3><p>{content.sms_body}</p></>}
        {campaign.channels.includes('email') && <><h3>{t.email}{name}</h3><p><strong>{content.email_subject}</strong></p><p>{content.email_body}</p></>}
      </Fragment>
    )
  })
}

function ChannelProgress({ channel, p }: { channel: Channel; p: Progress }) {
  const t = useT()
  const counts = p.counts[channel] ?? {}
  const shown = messageStatuses.filter((s) => counts[s] || ALWAYS.includes(s))
  return (
    <section aria-label={channelName(channel)}>
      <h3><ChannelIcon value={channel} />{channelName(channel)}</h3>
      <DotField counts={counts} />
      <dl className="legend">
        {shown.map((s) => (
          <div key={s} className={`k-${s}`}><dt>{t.messageStatus[s]}</dt><dd>{num(counts[s] ?? 0)}</dd></div>
        ))}
      </dl>
      <RateChart points={p.rate.map((r) => ({ at: r.at, n: r[channel] }))} />
    </section>
  )
}
