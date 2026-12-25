import type { Live } from '../compose'

/** The copy as the model writes it. */
export function Drafting({ live }: { live?: Live }) {
  const writing = !!live?.audience
  const step = !live ? 'Kampanya hazırlanıyor' : writing ? 'Kitle hazır, metinler yazılıyor' : 'Brief okunuyor, kitle çıkarılıyor'
  const { content, channels } = live ?? { content: undefined, channels: [] }
  return (
    <div className="drafting">
      <p className="step" role="status">{step}</p>
      {writing && content && channels.includes('sms') && (
        <section className="channel"><h2>SMS</h2><p className="writing">{content.sms_body}</p></section>
      )}
      {writing && content && channels.includes('email') && (
        <section className="channel"><h2>E-posta</h2><p className="writing subject">{content.email_subject}</p><p className="writing">{content.email_body}</p></section>
      )}
      {!writing && <div className="skeleton lines tall" />}
    </div>
  )
}
