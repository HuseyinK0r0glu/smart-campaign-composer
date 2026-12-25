import type { Content, Vars } from '../api'
import { render } from '../text'

export const SmsPreview = ({ text, vars }: { text: string; vars: Vars }) => (
  <div className="phone"><p className="bubble">{render(text, vars) || ' '}</p></div>
)

export const EmailPreview = ({ content, vars }: { content: Content; vars: Vars }) => (
  <article className="mail">
    <h4>{render(content.email_subject, vars) || ' '}</h4>
    <p>{render(content.email_body, vars)}</p>
  </article>
)
