import { useEffect, useRef, useState } from 'react'
import type { Campaign, Channel, MessageStatus, Progress } from '../api'
import { channelName, num } from '../text'
import { DotField } from './DotField'
import { RateChart } from './RateChart'
import { Recipients } from './Recipients'

export const STATUS: { key: MessageStatus; label: string }[] = [
  { key: 'sent', label: 'Gönderildi' },
  { key: 'sending', label: 'Gönderiliyor' },
  { key: 'retrying', label: 'Tekrar denenecek' },
  { key: 'queued', label: 'Sırada' },
  { key: 'skipped', label: 'İzin geri çekildi' },
  { key: 'failed', label: 'Gönderilemedi' },
  { key: 'unknown', label: 'Belirsiz' },
]
const ALWAYS: MessageStatus[] = ['sent', 'queued']

const problemText = {
  throttled: 'kez “yavaşla” (429) yanıtı alındı; bildirilen süre kadar beklendi',
  error: 'kez sağlayıcı hata verdi',
  no_answer: 'kez yanıt gelmeden bağlantı koptu; aynı anahtarla yeniden soruldu',
  rejected: 'istek sağlayıcı tarafından reddedildi',
} as const

const sum = (o: Partial<Record<string, number>> = {}) => Object.values(o).reduce<number>((a, b) => a + (b ?? 0), 0)

export function Delivery({ campaign, onFinished }: { campaign: Campaign; onFinished: () => void }) {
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

  if (!p) return <div className="delivery"><div className="skeleton lines tall" aria-label="Yükleniyor" /></div>

  const channels = campaign.channels
  const total = channels.reduce((a, ch) => a + sum(p.counts[ch]), 0)
  const sent = channels.reduce((a, ch) => a + (p.counts[ch]?.sent ?? 0), 0)
  const problems = (Object.keys(problemText) as (keyof typeof problemText)[]).filter((k) => p.problems[k])

  return (
    <div className="delivery">
      <div className="field-panel">
        <h2 aria-live={p.status === 'sending' ? 'off' : 'polite'}>
          {num(total)} mesajın {num(sent)} tanesi gönderildi
        </h2>
        {!online && <p className="offline" role="status">Canlı bağlantı koptu, yeniden bağlanılıyor. Gönderim sunucuda sürüyor.</p>}
        <div className={`channels channels-${channels.length}`}>
          {channels.map((ch) => <ChannelProgress key={ch} channel={ch} p={p} />)}
        </div>
        {problems.length > 0 && (
          <ul className="problems">{problems.map((k) => <li key={k}><strong>{num(p.problems[k]!)}</strong> {problemText[k]}</li>)}</ul>
        )}
      </div>
      <Recipients id={campaign.id} active={p.status === 'sending'} />
      <details className="sent-content">
        <summary>Onaylanan içerik</summary>
        {channels.includes('sms') && <><h3>SMS</h3><p>{campaign.content.sms_body}</p></>}
        {channels.includes('email') && <><h3>E-posta</h3><p><strong>{campaign.content.email_subject}</strong></p><p>{campaign.content.email_body}</p></>}
      </details>
    </div>
  )
}

function ChannelProgress({ channel, p }: { channel: Channel; p: Progress }) {
  const counts = p.counts[channel] ?? {}
  const shown = STATUS.filter((s) => counts[s.key] || ALWAYS.includes(s.key))
  return (
    <section aria-label={channelName[channel]}>
      <h3>{channelName[channel]}</h3>
      <DotField counts={counts} />
      <dl className="legend">
        {shown.map((s) => (
          <div key={s.key} className={`k-${s.key}`}><dt>{s.label}</dt><dd>{num(counts[s.key] ?? 0)}</dd></div>
        ))}
      </dl>
      <RateChart points={p.rate.map((r) => ({ at: r.at, n: r[channel] }))} />
    </section>
  )
}
