// Client-side mirror of the backend's personalization and length rules, for
// instant feedback while typing. The backend checks again on save and approval.
import type { Channel, MessageStatus, Vars } from './api'

export const LIMITS = { sms_body: 160, email_subject: 80, email_body: 5000 } as const
export const NAME_FALLBACK = 'değerli müşterimiz'
export const VARIABLES = [
  { key: 'first_name', label: 'Ad' },
  { key: 'last_name', label: 'Soyad' },
  { key: 'city', label: 'Şehir' },
] as const

export function render(template: string, vars: Vars): string {
  return template.replace(/\{\{\s*([^{}]*?)\s*\}\}/g, (raw, name: string) => {
    if (name === 'first_name') return vars.first_name.trim() || NAME_FALLBACK
    if (name === 'last_name' || name === 'city') return vars[name]
    return raw
  })
}

/** Length in characters after the longest personalization in the audience. */
export const longestLength = (template: string, longest: Vars) => [...render(template, longest).normalize('NFC')].length

// The GSM 03.38 basic set. Any other character, such as ş, ğ, ı or İ, switches
// the whole message to UCS-2 and cuts a part from 160 to 70 characters.
const GSM = /^[\n\r !"#$%&'()*+,\-./0-9:;<=>?@A-Za-z¡£¤¥§¿ÄÅÆÇÉÑÖØÜßàäåæèéìñòöøùüΓΔΘΛΞΠΣΦΨΩ_]*$/

/** How many SMS parts an operator would bill for this text. */
export function smsParts(text: string): number {
  const length = text.length // operators count UTF-16 units
  const [single, multi] = GSM.test(text) ? [160, 153] : [70, 67]
  return length <= single ? 1 : Math.ceil(length / multi)
}

export const channelName: Record<Channel, string> = { sms: 'SMS', email: 'E-posta' }

/** Message statuses in display order. */
export const messageStatuses: { key: MessageStatus; label: string }[] = [
  { key: 'sent', label: 'Gönderildi' },
  { key: 'sending', label: 'Gönderiliyor' },
  { key: 'retrying', label: 'Tekrar denenecek' },
  { key: 'queued', label: 'Sırada' },
  { key: 'skipped', label: 'İzin geri çekildi' },
  { key: 'failed', label: 'Gönderilemedi' },
  { key: 'unknown', label: 'Belirsiz' },
]

const numbers = new Intl.NumberFormat('tr-TR')
export const num = (n: number) => numbers.format(n)

const dates = new Intl.DateTimeFormat('tr-TR', { day: 'numeric', month: 'long', hour: '2-digit', minute: '2-digit' })
export const when = (iso: string) => dates.format(new Date(iso))
