import { Fragment } from 'react'
import type { Field } from '../api'
import type { Live } from '../compose'
import { versionKey, versionName } from '../text'
import { useT } from '../i18n'
import { ChannelIcon } from './Status'

/** The copy as the model writes it. */
export function Drafting({ live }: { live?: Live }) {
  const t = useT()
  const writing = !!live?.audience
  const step = !live ? t.stepStart : writing ? t.stepWriting : t.stepBrief
  const texts = live?.texts ?? []
  const channels = live?.channels ?? []
  return (
    <div className="drafting">
      <p className="step" role="status">{step}</p>
      {writing && texts.map(({ content, ...version }, i) => {
        // The caret sits at the end of the field being written: the last one with text.
        const field = i === texts.length - 1 && (['email_body', 'email_subject', 'sms_body'] as const).find((f) => content[f])
        const cls = (f: Field) => `writing${f === field ? ' active' : ''}`
        const named = versionName(version, live?.languageMode === 'recipient')
        const name = named && ` · ${named}`
        return (
          <Fragment key={versionKey(version)}>
            {channels.includes('sms') && (
              <section className="channel"><h2><ChannelIcon value="sms" />SMS{name}</h2><p className={cls('sms_body')}>{content.sms_body}</p></section>
            )}
            {channels.includes('email') && (
              <section className="channel"><h2><ChannelIcon value="email" />{t.email}{name}</h2><p className={`${cls('email_subject')} subject`}>{content.email_subject}</p><p className={cls('email_body')}>{content.email_body}</p></section>
            )}
          </Fragment>
        )
      })}
      {!writing && <div className="skeleton lines tall" />}
    </div>
  )
}
