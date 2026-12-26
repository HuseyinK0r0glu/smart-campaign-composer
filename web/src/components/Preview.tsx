import type { Content, Vars } from '../api'
import { render } from '../text'
import type { Lang } from '../i18n'

export const SmsPreview = ({ text, vars, copy }: { text: string; vars: Vars; copy: Lang }) => (
  <div className="phone"><p className="bubble">{render(text, vars, copy) || ' '}</p></div>
)

export const EmailPreview = ({ content, vars, copy }: { content: Content; vars: Vars; copy: Lang }) => (
  <article className="mail">
    <h4>{render(content.email_subject, vars, copy) || ' '}</h4>
    <p>{render(content.email_body, vars, copy)}</p>
  </article>
)
