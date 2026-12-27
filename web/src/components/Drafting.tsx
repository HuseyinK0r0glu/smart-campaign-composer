import type { Field } from '../api'
import type { Live } from '../compose'
import { useT } from '../i18n'
import { ChannelIcon } from './Status'

/** The copy as the model writes it. */
export function Drafting({ live }: { live?: Live }) {
  const t = useT()
  const writing = !!live?.audience
  const step = !live ? t.stepStart : writing ? t.stepWriting : t.stepBrief
  const { content, channels } = live ?? { content: undefined, channels: [] }
  // The caret sits at the end of the field being written: the last one with text.
  const field = content && (['email_body', 'email_subject', 'sms_body'] as const).find((f) => content[f])
  const cls = (f: Field) => `writing${f === field ? ' active' : ''}`
  return (
    <div className="drafting">
      <p className="step" role="status">{step}</p>
      {writing && content && channels.includes('sms') && (
        <section className="channel"><h2><ChannelIcon value="sms" />SMS</h2><p className={cls('sms_body')}>{content.sms_body}</p></section>
      )}
      {writing && content && channels.includes('email') && (
        <section className="channel"><h2><ChannelIcon value="email" />{t.email}</h2><p className={`${cls('email_subject')} subject`}>{content.email_subject}</p><p className={cls('email_body')}>{content.email_body}</p></section>
      )}
      {!writing && <div className="skeleton lines tall" />}
    </div>
  )
}
