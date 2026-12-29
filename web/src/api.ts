// Calls to the backend API. The types come from contracts/openapi.yaml.
import type { components } from './contract.gen'
import { getLang, t } from './i18n'

type Schemas = components['schemas']

export type Channel = Schemas['Channel']
export type CampaignStatus = Schemas['CampaignStatus']
/** "retrying" is a queued message that already had an attempt. */
export type MessageStatus = Schemas['MessageStatus'] | 'retrying'
export type Field = Schemas['ContentField']
export type Content = Schemas['Content']
export type Text = Schemas['Text']
export type CopyLanguage = Schemas['CopyLanguage']
export type Variant = Schemas['Variant']
export type LanguageMode = Schemas['LanguageMode']
export type Vars = Schemas['Vars']
export type Issue = Schemas['Issue']
export type Audience = Schemas['Audience']
export type AudienceGroup = Schemas['AudienceGroup']
export type Analysis = Schemas['Analysis']
export type Campaign = Schemas['Campaign']
export type Summary = Schemas['CampaignSummary']
export type CampaignList = Schemas['CampaignList']
export type CampaignSort = Schemas['CampaignSort']
export type Progress = Schemas['Progress']
export type VariantProgress = Schemas['VariantProgress']
export type Message = Schemas['Message']

/** In the order of how much they need the marketer. */
export const campaignStatuses: CampaignStatus[] = ['needs_input', 'draft', 'failed', 'composing', 'scheduled', 'sending', 'completed']

export class ApiError extends Error {
  constructor(message: string, readonly status: number, readonly issues?: Issue[], readonly reach?: Schemas['Reach']) {
    super(message)
  }
}

async function request(method: string, path: string, body?: unknown): Promise<Response> {
  let res: Response
  try {
    res = await fetch(path, {
      method,
      headers: { 'Accept-Language': getLang(), ...(body === undefined ? undefined : { 'Content-Type': 'application/json' }) },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
  } catch {
    throw new ApiError(t().offline, 0)
  }
  if (!res.ok) {
    const e = (await res.json().catch(() => null)) as Schemas['Error'] | null
    throw new ApiError(e?.error ?? t().unexpected, res.status, e?.issues, e?.reach)
  }
  return res
}

const json = async <T>(method: string, path: string, body?: unknown) => (await request(method, path, body)).json() as Promise<T>

export const api = {
  meta: () => json<Schemas['Meta']>('GET', '/api/meta'),
  list: (query: string) => json<CampaignList>('GET', `/api/campaigns?${query}`),
  get: (id: string) => json<Campaign>('GET', `/api/campaigns/${id}`),
  edit: (id: string, version: number, channels: Channel[], texts: Text[]) =>
    json<Campaign>('PATCH', `/api/campaigns/${id}`, { version, channels, texts } satisfies Schemas['EditRequest']),
  /** Sends right away, or at a later time. seen is the recipient count on screen. */
  approve: (id: string, version: number, seen: Schemas['Reach'], at?: Date) =>
    json<Campaign>('POST', `/api/campaigns/${id}/approve`, { version, ...seen, ...(at && { scheduled_at: at.toISOString() }) } satisfies Schemas['ApproveRequest']),
  cancel: (id: string, version: number) => json<Campaign>('POST', `/api/campaigns/${id}/cancel`, { version } satisfies Schemas['CancelRequest']),
  messages: (id: string, status: string, page: number) =>
    json<Message[]>('GET', `/api/campaigns/${id}/messages?status=${status}&page=${page}`),
  setConsent: (userId: number, channel: Channel, granted: boolean) =>
    json<Schemas['Consent']>('PUT', `/api/users/${userId}/consent`, { channel, granted } satisfies Schemas['ConsentRequest']),
}

export type CreateRequest = Schemas['CreateRequest']
export type ComposeEvent =
  | { event: 'campaign'; data: Schemas['CreatedEvent'] }
  | { event: 'audience'; data: Schemas['AudienceEvent'] }
  | { event: 'delta'; data: Schemas['DeltaEvent'] }
  | { event: 'reset'; data: object }
  | { event: 'done'; data: Campaign }
  | { event: 'error'; data: Schemas['Error'] }

/** Creates a campaign and reports the AI's work as it streams in. */
export async function compose(body: CreateRequest, on: (e: ComposeEvent) => void): Promise<void> {
  const res = await request('POST', '/api/campaigns', body)
  if (!res.body) throw new ApiError(t().offline, 0)
  const parse = sseParser((event, data) => on({ event, data: JSON.parse(data) } as ComposeEvent))
  const reader = res.body.pipeThrough(new TextDecoderStream()).getReader()
  try {
    for (;;) {
      const { done, value } = await reader.read()
      if (done) return
      parse(value)
    }
  } catch {
    throw new ApiError(t().offline, 0)
  }
}

/** Incremental server-sent events parser. EventSource cannot send a POST. */
export function sseParser(emit: (event: string, data: string) => void) {
  let buffer = ''
  return (chunk: string) => {
    buffer += chunk
    const blocks = buffer.split('\n\n')
    buffer = blocks.pop() ?? ''
    for (const block of blocks) {
      let event = 'message'
      const data: string[] = []
      for (const line of block.split('\n')) {
        if (line.startsWith('event: ')) event = line.slice(7)
        else if (line.startsWith('data: ')) data.push(line.slice(6))
      }
      if (data.length) emit(event, data.join('\n'))
    }
  }
}
