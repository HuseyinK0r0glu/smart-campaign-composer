import { Fragment, useEffect, useRef, useState } from 'react'
import type { Campaign, Channel, MessageStatus, Progress, VariantProgress } from '../api'
import { messageStatuses, channelName, num, versionKey, versionName } from '../text'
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
      {p.variants.length > 0 && <Variants variants={p.variants} channels={channels} />}
      <details className="sent-content">
        <summary>{t.approved}</summary>
        <ApprovedTexts campaign={campaign} />
      </details>
      <Recipients id={campaign.id} active={p.status === 'sending'} />
    </div>
  )
}

/** Delivery by variant. The provider reports no opens or clicks, so there is no winner to show. */
function Variants({ variants, channels }: { variants: VariantProgress[]; channels: Channel[] }) {
  const t = useT()
  const total = (v: VariantProgress, ...statuses: MessageStatus[]) =>
    channels.reduce((n, ch) => n + statuses.reduce((m, s) => m + (v.counts[ch]?.[s] ?? 0), 0), 0)
  return (
    <section className="variants">
      <h2>{t.abResults}</h2>
      <div className="table-wrap" tabIndex={0} role="region" aria-label={t.abResults}>
        <table>
          <thead><tr>
            <th>{t.variantLabel}</th><th className="n">{t.people}</th>
            {channels.map((ch) => <th key={ch} className="n">{t.sentOn(channelName(ch))}</th>)}
            <th className="n">{t.messageStatus.skipped}</th><th className="n">{t.messageStatus.failed}</th><th className="n">{t.messageStatus.unknown}</th>
          </tr></thead>
          <tbody>{variants.map((v) => (
            <tr key={v.variant}>
              <td><strong>{v.variant.toUpperCase()}</strong></td><td className="n">{num(v.people)}</td>
              {channels.map((ch) => <td key={ch} className="n">{num(v.counts[ch]?.sent ?? 0)} / {num(sum(v.counts[ch]))}</td>)}
              <td className="n">{num(total(v, 'skipped'))}</td><td className="n">{num(total(v, 'failed'))}</td><td className="n">{num(total(v, 'unknown'))}</td>
            </tr>
          ))}</tbody>
        </table>
      </div>
      <p className="hint">{t.noWinner}</p>
    </section>
  )
}

export function ApprovedTexts({ campaign }: { campaign: Campaign }) {
  const t = useT()
  return campaign.texts.map(({ content, ...version }) => {
    const named = versionName(version, campaign.language_mode === 'recipient')
    const name = named && ` · ${named}`
    return (
      <Fragment key={versionKey(version)}>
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
