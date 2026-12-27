// Types and calls for the backend API.
import { getLang, t, type Lang } from './i18n'

export type Channel = 'sms' | 'email'
export type CampaignStatus = 'composing' | 'draft' | 'needs_input' | 'failed' | 'sending' | 'completed'
export type MessageStatus = 'queued' | 'retrying' | 'sending' | 'sent' | 'failed' | 'skipped' | 'unknown'
export type Field = 'sms_body' | 'email_subject' | 'email_body'
export type Content = Record<Field, string>
export type Vars = { first_name: string; last_name: string; city: string }

export type Issue = { field: Field; message: string; blocking: boolean }
export type Audience = { matched: number; sms: number; email: number; none: number; longest: Vars; sample: Vars[] | null }
export type Analysis = { language?: Lang; offer: string; tone: string; notes: string[] | null }

export type Campaign = {
  id: string
  brief: string
  status: CampaignStatus
  llm: string
  message: string
  analysis: Analysis | null
  channels: Channel[]
  content: Content
  version: number
  created_at: string
  approved_at: string | null
  completed_at: string | null
  rule_text: string[][]
  audience: Audience | null
  issues: Issue[]
}

/** In the order of how much they need the marketer. */
export const campaignStatuses: CampaignStatus[] = ['needs_input', 'draft', 'failed', 'composing', 'sending', 'completed']

export type Summary = { id: string; brief: string; status: CampaignStatus; created_at: string; total: number; sent: number }
export type CampaignList = { campaigns: Summary[]; counts: Partial<Record<CampaignStatus, number>>; page_size: number }

export type Progress = {
  status: CampaignStatus
  counts: Partial<Record<Channel, Partial<Record<MessageStatus, number>>>>
  rate: { at: string; sms: number; email: number }[]
  problems: Partial<Record<'throttled' | 'error' | 'no_answer' | 'rejected', number>>
}

export type Message = {
  id: string
  user_id: number
  name: string
  channel: Channel
  recipient: string
  status: Exclude<MessageStatus, 'retrying'>
  attempts: number
  error: string
  consent: boolean
  updated_at: string
}

export class ApiError extends Error {
  constructor(message: string, readonly status: number, readonly issues?: Issue[]) {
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
    const e = (await res.json().catch(() => null)) as { error?: string; issues?: Issue[] } | null
    throw new ApiError(e?.error ?? t().unexpected, res.status, e?.issues)
  }
  return res
}

const json = async <T>(method: string, path: string, body?: unknown) => (await request(method, path, body)).json() as Promise<T>

export const api = {
  meta: () => json<{ llm: string; mock: boolean }>('GET', '/api/meta'),
  list: (query: string) => json<CampaignList>('GET', `/api/campaigns?${query}`),
  get: (id: string) => json<Campaign>('GET', `/api/campaigns/${id}`),
  edit: (id: string, version: number, channels: Channel[], content: Content) =>
    json<Campaign>('PATCH', `/api/campaigns/${id}`, { version, channels, content }),
  approve: (id: string, version: number) => json<Campaign>('POST', `/api/campaigns/${id}/approve`, { version }),
  messages: (id: string, status: string, page: number) =>
    json<Message[]>('GET', `/api/campaigns/${id}/messages?status=${status}&page=${page}`),
  setConsent: (userId: number, channel: Channel, granted: boolean) =>
    json('PUT', `/api/users/${userId}/consent`, { channel, granted }),
}

export type ComposeEvent =
  | { event: 'campaign'; data: { id: string } }
  | { event: 'audience'; data: { analysis: Analysis & { channels: Channel[] }; rule_text: string[][]; audience: Audience } }
  | { event: 'delta'; data: { field: Field; text: string } }
  | { event: 'reset'; data: object }
  | { event: 'done'; data: Campaign }
  | { event: 'error'; data: { error: string } }

/** Creates a campaign and reports the AI's work as it streams in. */
export async function compose(brief: string, on: (e: ComposeEvent) => void): Promise<void> {
  const res = await request('POST', '/api/campaigns', { brief })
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
