// The interface language: English or Turkish. It is kept in the browser and sent
// with every API call, so the backend answers in the same language. The language
// of a campaign's copy is separate; it follows the brief.
import { useSyncExternalStore } from 'react'
import type { CampaignStatus, MessageStatus } from './api'

export type Lang = 'en' | 'tr'
export const languages: { key: Lang; name: string }[] = [{ key: 'tr', name: 'Türkçe' }, { key: 'en', name: 'English' }]

const en = {
  skip: 'Skip to content', menu: 'Main menu', language: 'Language', newCampaign: 'New campaign', campaigns: 'Campaigns',
  notFound: 'Page not found', startNew: 'Start a new campaign',
  mock: 'Running on the mock LLM', mockHint: 'ANTHROPIC_API_KEY is not set; the texts come from a rule-based stand-in.',
  tryAgain: 'Try again', loading: 'Loading', offline: 'Could not reach the server. Check your connection and try again.',
  unexpected: 'Something went wrong, try again.',

  hero: 'Who do you want to reach, and what should they hear?', request: 'Your campaign request', prepare: 'Prepare campaign',
  examples: [
    'Remind users in Istanbul who added a product to their cart in the last 30 days but did not make a purchase about our 30% discount. Keep it friendly but short.',
    'Tell women who have not made a purchase in 90 days that we have given them a 20 percent discount.',
    'Announce our weekend campaign to customers in Ankara and Izmir by SMS only.',
  ],
  examplesTitle: 'Start from an example',
  placeholder: 'For example: Remind users in Istanbul who added a product to their cart in the last 30 days but did not…',
  briefHelp: 'Describe the audience, the offer and the tone. Nothing is sent until you approve it.',
  briefShort: 'Describe in a few words who should receive what.', briefLong: (max: number) => `The brief can be at most ${max} characters.`,
  preparing: 'Preparing…',
  languageMode: 'Message language', languageModes: { single: 'One for everyone, from the brief', recipient: 'Each recipient’s own' },
  languages: { en: 'English', tr: 'Turkish' },

  cannotOpen: 'The campaign could not be opened', editBrief: 'Edit the brief', prepareAgain: 'Prepare again',
  noCampaigns: 'No campaigns yet. Your first one will appear here once you write a brief.',
  sentOf: (sent: string, total: string) => `${sent} / ${total} sent`, nothingSent: 'Nothing sent',
  noMatches: 'No campaigns match these filters.', clearFilters: 'Clear filters', filterStatus: 'Filter by status',
  search: 'Search briefs', period: 'Created', pages: 'Pages',
  periods: [['', 'Any time'], ['1', 'Last 24 hours'], ['7', 'Last 7 days'], ['30', 'Last 30 days']],
  listColumns: { brief: 'Brief', status: 'Status', messages: 'Messages', date: 'Created' },
  status: {
    composing: 'Preparing', draft: 'Awaiting approval', needs_input: 'Needs input', failed: 'Could not prepare', sending: 'Sending', completed: 'Completed', scheduled: 'Scheduled',
  } as Record<CampaignStatus, string>,

  audience: 'Audience', matched: 'people matched', or: 'or', consent: 'Contact consent',
  consentHint: 'Nobody is contacted on a channel they have not consented to.',
  noConsent: (n: string) => `Left out with no consent on either channel: ${n}.`, notes: 'Notes from the AI',

  stepStart: 'Preparing the campaign', stepBrief: 'Reading the brief, working out the audience', stepWriting: 'Audience ready, writing the messages',

  email: 'Email', messages: 'Messages', previewAs: 'Preview as', nameless: 'User without a name',
  abTest: 'A/B test: two variants, each to half of the people', variant: (name: string) => `Variant ${name}`, variantLabel: 'Variant',
  abResults: 'Delivery by variant', people: 'People', sentOn: (channel: string) => `${channel} sent`,
  noWinner: 'This shows delivery only. The mock provider reports no opens or clicks, so it cannot say which variant works better.',
  versions: 'Versions of the copy', nobodyGets: 'Nobody gets this version', hasProblem: 'Has a problem',
  toPeople: (n: string) => `To ${n} people`, notSent: 'Will not be sent', smsText: 'SMS text', subject: 'Subject', body: 'Body',
  parts: (n: number) => `Carriers may bill this as ${n} parts because of its length or non-GSM characters such as ş and ğ, which names can contain.`,
  previewOf: (channel: string) => `${channel} preview`, approval: 'Approval', refresh: 'Refresh the page',
  confirm: (n: string) => `${n} messages will start sending immediately.`, noUndo: 'This cannot be undone.',
  fixFirst: 'Fix the marked problems before approving.', nobody: 'Nobody has consented to the selected channel.',
  count: (n: string) => `${n} messages`, saving: 'Saving…', saved: 'Changes saved', cancel: 'Cancel', starting: 'Starting…',
  send: (n: string) => `Send ${n} messages`, approve: 'Approve and send',
  schedule: 'Schedule', sendingTime: 'Sending time', scheduleFor: (n: string) => `Schedule ${n} messages`, scheduling: 'Scheduling…',
  audienceLater: 'The audience is worked out again at that time, so the number can change. You can cancel until then.',
  notPast: 'Choose a time in the future.',
  scheduledFor: (date: string) => `Sending starts on ${date}`, startsSoon: 'Starting now…',
  estimate: (n: string) => `${n} messages with today’s audience.`,
  cancelSchedule: 'Cancel and edit', cancelling: 'Cancelling…',
  startProblems: {
    nobody: 'The scheduled campaign was not sent: at the sending time nobody in the audience could be contacted.',
    content: 'The scheduled campaign was not sent: at the sending time a text broke a rule, for example because of a longer name in the audience. Check the texts and approve again.',
  },
  insert: 'Insert:', insertInto: (variable: string, field: string) => `Insert ${variable} into ${field}`,
  variables: { first_name: 'First name', last_name: 'Last name', city: 'City' },
  over: (n: string) => `${n} characters over the limit.`, longest: 'Length is counted with the longest value in the audience',
  fallback: (name: string) => ` (people without a name get “${name}”)`,

  progress: (sent: string, total: string) => `${sent} of ${total} messages sent`,
  reconnecting: 'The live connection dropped and is reconnecting. Sending continues on the server.', approved: 'Approved content',
  problems: {
    throttled: '“slow down” (429) responses; sending waited as long as the provider asked', error: 'provider errors',
    no_answer: 'connections dropped before an answer; retried with the same key', rejected: 'requests rejected by the provider',
  },
  square: (n: number) => (n === 1 ? 'Each square is one message' : `Each square is ${n} messages`),
  rate: 'Requests per second, last minute', ratePeak: (peak: number, limit: number) => `peak ${peak}, limit ${limit}`,
  rateLabel: (peak: number, limit: number) => `Peak of ${peak} requests per second, limit ${limit}`, requests: 'requests',
  recipients: 'Recipients', statusLabel: 'Status', all: 'All', noMessages: 'No messages with this status.', recipientTable: 'Recipient table',
  columns: ['Recipient', 'Channel', 'Status', 'Attempts', 'Consent'],
  withdraw: 'Withdraw', withdrawFor: (name: string, channel: string) => `Withdraw ${channel} consent for ${name}`, none: 'None',
  previous: 'Previous', next: 'Next', page: (n: number) => `Page ${n}`,
  messageStatus: {
    sent: 'Sent', sending: 'Sending', retrying: 'Will retry', queued: 'Queued', skipped: 'Consent withdrawn', failed: 'Failed', unknown: 'Unknown',
  } as Record<MessageStatus, string>,
  errors: {
    consent_withdrawn: 'Consent withdrawn', no_answer: 'No answer from the provider', cut_off: 'The provider response was cut off',
    interrupted: 'Sending was interrupted several times', busy: 'The provider stayed busy', unconfirmed: 'delivery could not be confirmed', http: 'The provider returned HTTP',
  },
}

const tr: typeof en = {
  skip: 'İçeriğe geç', menu: 'Ana menü', language: 'Dil', newCampaign: 'Yeni kampanya', campaigns: 'Kampanyalar',
  notFound: 'Sayfa bulunamadı', startNew: 'Yeni kampanyaya dön',
  mock: 'Mock LLM ile çalışıyor', mockHint: 'ANTHROPIC_API_KEY tanımlı değil; metinler kural tabanlı bir taklitten geliyor.',
  tryAgain: 'Tekrar dene', loading: 'Yükleniyor', offline: 'Sunucuya ulaşılamadı. Bağlantını kontrol edip tekrar dene.',
  unexpected: 'Beklenmeyen bir hata oluştu, tekrar dene.',

  hero: 'Kime, ne söylemek istiyorsun?', request: 'Kampanya isteğin', prepare: 'Kampanyayı hazırla',
  examples: [
    "Son 30 günde sepetine ürün ekleyip alışveriş yapmayan İstanbul'daki kullanıcılara %30 indirim hatırlatması gönder. Samimi ama kısa olsun.",
    '90 gündür alışveriş yapmayan kadın müşterilere yüzde 20 indirim tanımladığımızı haber ver.',
    "Ankara ve İzmir'deki müşterilere sadece SMS ile hafta sonu kampanyamızı duyur.",
  ],
  examplesTitle: 'Bir örnekle başla',
  placeholder: "Örneğin: Son 30 günde sepetine ürün ekleyip alışveriş yapmayan İstanbul'daki kullanıcılara…",
  briefHelp: 'Kitleyi, teklifi ve üslubu yaz. Göndermeden önce her şeyi onaylayacaksın.',
  briefShort: 'Kime ne göndermek istediğini birkaç kelimeyle anlat.', briefLong: (max) => `Brief en fazla ${max} karakter olabilir.`,
  preparing: 'Hazırlanıyor…',
  languageMode: 'Mesaj dili', languageModes: { single: "Herkese tek dil, brief'e göre", recipient: 'Her alıcıya kendi dili' },
  languages: { en: 'İngilizce', tr: 'Türkçe' },

  cannotOpen: 'Kampanya açılamadı', editBrief: "Brief'i düzenle", prepareAgain: 'Tekrar hazırla',
  noCampaigns: "Henüz kampanya yok. İlk brief'ini yazdığında burada görünecek.",
  sentOf: (sent, total) => `${sent} / ${total} gönderildi`, nothingSent: 'Gönderim yok',
  noMatches: 'Bu filtrelere uyan kampanya yok.', clearFilters: 'Filtreleri temizle', filterStatus: 'Duruma göre filtrele',
  search: "Brief'lerde ara", period: 'Oluşturulma', pages: 'Sayfalar',
  periods: [['', 'Tüm zamanlar'], ['1', 'Son 24 saat'], ['7', 'Son 7 gün'], ['30', 'Son 30 gün']],
  listColumns: { brief: 'Brief', status: 'Durum', messages: 'Mesajlar', date: 'Oluşturulma' },
  status: {
    composing: 'Hazırlanıyor', draft: 'Onay bekliyor', needs_input: 'Bilgi gerekiyor', failed: 'Hazırlanamadı', sending: 'Gönderiliyor', completed: 'Tamamlandı', scheduled: 'Planlandı',
  },

  audience: 'Kitle', matched: 'kişi eşleşti', or: 'ya da', consent: 'İletişim izni',
  consentHint: 'İzni olmayana o kanaldan mesaj gitmez.',
  noConsent: (n) => `${n} kişi hiçbir kanala izin vermediği için dışarıda.`, notes: "AI'ın notları",

  stepStart: 'Kampanya hazırlanıyor', stepBrief: 'Brief okunuyor, kitle çıkarılıyor', stepWriting: 'Kitle hazır, metinler yazılıyor',

  email: 'E-posta', messages: 'Mesajlar', previewAs: 'Önizlenen kişi', nameless: 'İsmi olmayan kullanıcı',
  abTest: 'A/B testi: iki varyant, her biri kişilerin yarısına', variant: (name) => `Varyant ${name}`, variantLabel: 'Varyant',
  abResults: 'Varyantlara göre gönderim', people: 'Kişi', sentOn: (channel) => `Giden ${channel}`,
  noWinner: 'Burada yalnızca gönderim görünür. Mock sağlayıcı açılma ve tıklama bildirmediği için hangi varyantın daha iyi olduğu söylenemez.',
  versions: 'Metnin sürümleri', nobodyGets: 'Bu sürümü alacak kimse yok', hasProblem: 'Sorun var',
  toPeople: (n) => `${n} kişiye`, notSent: 'Gönderilmeyecek', smsText: 'SMS metni', subject: 'Konu', body: 'Metin',
  parts: (n) => `Uzunluk veya ş, ğ gibi Türkçe karakterler nedeniyle operatörde ${n} parça sayılabilir.`,
  previewOf: (channel) => `${channel} önizlemesi`, approval: 'Onay', refresh: 'Sayfayı yenile',
  confirm: (n) => `${n} mesaj hemen gönderilmeye başlayacak.`, noUndo: 'Bu işlem geri alınamaz.',
  fixFirst: 'Onaylamadan önce işaretli sorunları gider.', nobody: 'Seçili kanala izin veren kimse yok.',
  count: (n) => `${n} mesaj`, saving: 'Kaydediliyor…', saved: 'Değişiklikler kaydedildi', cancel: 'Vazgeç', starting: 'Başlatılıyor…',
  send: (n) => `${n} mesajı gönder`, approve: 'Onayla ve gönder',
  schedule: 'Planla', sendingTime: 'Gönderim zamanı', scheduleFor: (n) => `${n} mesajı planla`, scheduling: 'Planlanıyor…',
  audienceLater: 'Kitle o anda yeniden hesaplanır, bu yüzden sayı değişebilir. O zamana kadar iptal edebilirsin.',
  notPast: 'Gelecekte bir zaman seç.',
  scheduledFor: (date) => `Gönderim ${date} tarihinde başlayacak`, startsSoon: 'Şimdi başlıyor…',
  estimate: (n) => `Bugünkü kitleyle ${n} mesaj.`,
  cancelSchedule: 'İptal et ve düzenle', cancelling: 'İptal ediliyor…',
  startProblems: {
    nobody: 'Planlanan kampanya gönderilmedi: gönderim anında kitlede ulaşılabilecek kimse yoktu.',
    content: 'Planlanan kampanya gönderilmedi: gönderim anında bir metin kurala uymadı, örneğin kitleye daha uzun isimli biri girdi. Metinleri kontrol edip yeniden onayla.',
  },
  insert: 'Ekle:', insertInto: (variable, field) => `${field} alanına ${variable} ekle`,
  variables: { first_name: 'Ad', last_name: 'Soyad', city: 'Şehir' },
  over: (n) => `${n} karakter fazla.`, longest: 'Uzunluk, kitledeki en uzun değerle hesaplanır',
  fallback: (name) => ` (ismi olmayanlara “${name}” yazılır)`,

  progress: (sent, total) => `${total} mesajın ${sent} tanesi gönderildi`,
  reconnecting: 'Canlı bağlantı koptu, yeniden bağlanılıyor. Gönderim sunucuda sürüyor.', approved: 'Onaylanan içerik',
  problems: {
    throttled: 'kez “yavaşla” (429) yanıtı alındı; bildirilen süre kadar beklendi', error: 'kez sağlayıcı hata verdi',
    no_answer: 'kez yanıt gelmeden bağlantı koptu; aynı anahtarla yeniden soruldu', rejected: 'istek sağlayıcı tarafından reddedildi',
  },
  square: (n) => (n === 1 ? 'Her kare bir mesaj' : `Her kare ${n} mesaj`),
  rate: 'Saniyedeki istek, son 1 dakika', ratePeak: (peak, limit) => `en yüksek ${peak}, sınır ${limit}`,
  rateLabel: (peak, limit) => `Saniyede en fazla ${peak} istek gönderildi, sınır ${limit}`, requests: 'istek',
  recipients: 'Alıcılar', statusLabel: 'Durum', all: 'Tümü', noMessages: 'Bu durumda mesaj yok.', recipientTable: 'Alıcı tablosu',
  columns: ['Alıcı', 'Kanal', 'Durum', 'Deneme', 'İzin'],
  withdraw: 'Geri çek', withdrawFor: (name, channel) => `${name}, ${channel} iznini geri çek`, none: 'Yok',
  previous: 'Önceki', next: 'Sonraki', page: (n) => `Sayfa ${n}`,
  messageStatus: {
    sent: 'Gönderildi', sending: 'Gönderiliyor', retrying: 'Tekrar denenecek', queued: 'Sırada', skipped: 'İzin geri çekildi', failed: 'Gönderilemedi', unknown: 'Belirsiz',
  },
  errors: {
    consent_withdrawn: 'İzin geri çekildi', no_answer: 'Sağlayıcıdan yanıt alınamadı', cut_off: 'Sağlayıcının yanıtı yarım kaldı',
    interrupted: 'Gönderim birkaç kez yarıda kesildi', busy: 'Sağlayıcı sürekli yoğun', unconfirmed: 'teslim durumu doğrulanamadı', http: 'Sağlayıcının yanıtı: HTTP',
  },
}

const texts = { en, tr }
const KEY = 'lang'

function initial(): Lang {
  try {
    const saved = localStorage.getItem(KEY)
    if (saved === 'en' || saved === 'tr') return saved
  } catch { /* storage can be blocked */ }
  return navigator.language.toLowerCase().startsWith('tr') ? 'tr' : 'en'
}

let lang = initial()
document.documentElement.lang = lang
const listeners = new Set<() => void>()

export const getLang = () => lang
export function setLang(next: Lang) {
  lang = next
  document.documentElement.lang = next
  try { localStorage.setItem(KEY, next) } catch { /* the choice then lasts until reload */ }
  listeners.forEach((f) => f())
}

export const useLang = () => useSyncExternalStore((f) => { listeners.add(f); return () => { listeners.delete(f) } }, getLang)
/** The texts of the current language; re-renders the component when it changes. */
export const useT = () => texts[useLang()]
/** The same outside React. */
export const t = () => texts[lang]
