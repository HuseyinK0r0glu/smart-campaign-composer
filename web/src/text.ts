// Client-side mirror of the backend's personalization and length rules, for
// instant feedback while typing. The backend checks again on save and approval.
import type { Channel, CopyLanguage, MessageStatus, Variant, Vars } from './api'
import { getLang, t, type Lang } from './i18n'

export const LIMITS = { sms_body: 160, email_subject: 80, email_body: 5000 } as const
export const nameFallback = (copy: Lang) => (copy === 'tr' ? 'değerli müşterimiz' : 'valued customer')
export const VARIABLES = ['first_name', 'last_name', 'city'] as const

// The backend stores the English form of the two names that differ.
const turkishCity: Record<string, string> = { Istanbul: 'İstanbul', Izmir: 'İzmir' }

/** Fills in the placeholders of a message written in the language `copy`. */
export function render(template: string, vars: Vars, copy: Lang): string {
  return template.replace(/\{\{\s*([^{}]*?)\s*\}\}/g, (raw, name: string) => {
    if (name === 'first_name') return vars.first_name.trim() || nameFallback(copy)
    if (name === 'last_name') return vars.last_name
    if (name === 'city') return (copy === 'tr' && turkishCity[vars.city]) || vars.city
    return raw
  })
}

/** Length in characters after the longest personalization in the audience. */
export const longestLength = (template: string, longest: Vars, copy: Lang) => [...render(template, longest, copy).normalize('NFC')].length

// The GSM 03.38 basic set. Any other character, such as ş, ğ, ı or İ, switches
// the whole message to UCS-2 and cuts a part from 160 to 70 characters.
const GSM = /^[\n\r !"#$%&'()*+,\-./0-9:;<=>?@A-Za-z¡£¤¥§¿ÄÅÆÇÉÑÖØÜßàäåæèéìñòöøùüΓΔΘΛΞΠΣΦΨΩ_]*$/

/** How many SMS parts an operator would bill for this text. */
export function smsParts(text: string): number {
  const length = text.length // operators count UTF-16 units
  const [single, multi] = GSM.test(text) ? [160, 153] : [70, 67]
  return length <= single ? 1 : Math.ceil(length / multi)
}

export const channelName = (ch: Channel) => (ch === 'sms' ? 'SMS' : t().email)

/** Message statuses in display order. */
export const messageStatuses: MessageStatus[] = ['sent', 'sending', 'retrying', 'queued', 'skipped', 'failed', 'unknown']

/** Words an error code of a message, such as "http_503" or "no_answer unconfirmed". */
export function messageError(code: string): string {
  const { http, ...errors } = t().errors
  if (!/^[a-z0-9_]+( unconfirmed)?$/.test(code)) return code // written before there were codes
  return code.split(' ').map((c) => (c.startsWith('http_') ? `${http} ${c.slice(5)}` : (errors[c as keyof typeof errors] ?? c))).join('; ')
}

const locale = () => (getLang() === 'tr' ? 'tr-TR' : 'en-GB')
export const num = (n: number) => n.toLocaleString(locale())
export const when = (iso: string) =>
  new Date(iso).toLocaleString(locale(), { day: 'numeric', month: 'long', hour: '2-digit', minute: '2-digit' })

/** A date in full, for a time that can be months away. */
export const fullDate = (at: Date) =>
  at.toLocaleString(locale(), { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric', hour: '2-digit', minute: '2-digit' })

/** The time zone of this browser at that moment, such as "Europe/Istanbul, GMT+3". */
export function zone(at: Date): string {
  const offset = new Intl.DateTimeFormat('en-GB', { timeZoneName: 'shortOffset' }).formatToParts(at).find((p) => p.type === 'timeZoneName')!.value
  return `${Intl.DateTimeFormat().resolvedOptions().timeZone}, ${offset}`
}

/** The value of a datetime-local input, which is always in the browser's time zone. */
export function localInput(at: Date): string {
  const two = (n: number) => String(n).padStart(2, '0')
  return `${at.getFullYear()}-${two(at.getMonth() + 1)}-${two(at.getDate())}T${two(at.getHours())}:${two(at.getMinutes())}`
}

/** What tells the texts of one campaign apart. */
export type Version = { language: CopyLanguage; variant?: Variant }
export const sameVersion = (a: Version, b: Version) => a.language === b.language && a.variant === b.variant
export const versionKey = (v: Version) => `${v.variant ?? ''}${v.language}`

/** The name of a version by what differs in its campaign, such as "A · Turkish". Empty for the only one. */
export function versionName(v: Version, languages: boolean): string {
  return [v.variant && t().variant(v.variant.toUpperCase()), languages && t().languages[v.language]].filter(Boolean).join(' · ')
}
