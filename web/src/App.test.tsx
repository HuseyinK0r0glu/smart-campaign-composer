import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeAll, expect, test, vi } from 'vitest'
import type { Campaign, Message, Progress } from './api'

beforeAll(() => {
  window.scrollTo = () => undefined
  vi.stubGlobal('ResizeObserver', class { observe() {} disconnect() {} })
  HTMLCanvasElement.prototype.getContext = () => null
})
afterEach(() => { cleanup(); vi.unstubAllGlobals() })

const base: Campaign = {
  id: 'c1', brief: 'İzmir kampanyası', status: 'draft', llm: 'mock', message: '', analysis: { offer: '', tone: '', notes: [] },
  channels: ['sms'], content: { sms_body: 'Merhaba', email_subject: '', email_body: '' }, version: 1,
  created_at: '2026-01-01T00:00:00Z', approved_at: null, completed_at: null, rule_text: [['şehri İzmir olan']],
  audience: { matched: 5, sms: 3, email: 2, none: 0, longest: { first_name: 'Ali', last_name: 'Kaya', city: 'İzmir' }, sample: null }, issues: [],
}
const row: Message = { id: 'm1', user_id: 7, name: 'Ali Kaya', channel: 'sms', recipient: '+90', status: 'sent', attempts: 1, error: '', consent: true, updated_at: '' }
const progress: Progress = { status: 'completed', counts: { sms: { sent: 3 } }, rate: [{ at: '2026-01-01T00:00:00Z', sms: 3, email: 0 }], problems: { throttled: 1 } }

function backend(routes: Record<string, (init?: RequestInit) => Response>) {
  vi.stubGlobal('fetch', async (url: string, init?: RequestInit) => {
    if (url === '/api/meta') return Response.json({ llm: 'mock', mock: true })
    return (routes[`${init?.method ?? 'GET'} ${url.split('?')[0]}`] ?? (() => Response.json({ error: 'Kayıt bulunamadı.' }, { status: 404 })))(init)
  })
}

// Imported here so that a module cycle anywhere in the app fails the suite.
async function open(path: string) {
  const { App } = await import('./App')
  render(<MemoryRouter initialEntries={[path]}><App /></MemoryRouter>)
}

test('a brief streams into a reviewable draft', async () => {
  const events: [string, unknown][] = [
    ['campaign', { id: 'c1' }],
    ['audience', { analysis: { channels: ['sms'], notes: [] }, rule_text: base.rule_text, audience: base.audience }],
    ['delta', { field: 'sms_body', text: 'Merhaba' }],
    ['done', base],
  ]
  backend({ 'POST /api/campaigns': () => new Response(events.map(([e, d]) => `event: ${e}\ndata: ${JSON.stringify(d)}\n\n`).join('')) })
  await open('/')
  await userEvent.type(screen.getByLabelText('Kampanya isteğin'), "İzmir'deki kullanıcılara haber ver")
  await userEvent.click(screen.getByRole('button', { name: 'Kampanyayı hazırla' }))
  await screen.findByRole('button', { name: 'Onayla ve gönder' })
  screen.getByText('şehri İzmir olan')
  expect(screen.getByLabelText<HTMLTextAreaElement>('SMS metni').value).toBe('Merhaba')
})

test('a rejected brief keeps the text and explains why', async () => {
  backend({ 'POST /api/campaigns': () => Response.json({ error: 'Sunucu meşgul.' }, { status: 500 }) })
  await open('/')
  const box = screen.getByLabelText<HTMLTextAreaElement>('Kampanya isteğin')
  await userEvent.type(box, 'Ankara için bir kampanya')
  await userEvent.click(screen.getByRole('button', { name: 'Kampanyayı hazırla' }))
  await screen.findByText('Sunucu meşgul.')
  expect(box.value).toBe('Ankara için bir kampanya')
})

test('a question from the AI leads back to the brief', async () => {
  backend({ 'GET /api/campaigns/c1': () => Response.json({ ...base, status: 'needs_input', message: 'Kime?', rule_text: [], audience: null }) })
  await open('/kampanyalar/c1')
  await screen.findByText('Kime?')
  expect(screen.getByLabelText<HTMLTextAreaElement>("Brief'i düzenle").value).toBe(base.brief)
})

test('delivery shows progress and lets consent be withdrawn', async () => {
  let consent: unknown
  backend({
    'GET /api/campaigns/c1': () => Response.json({ ...base, status: 'completed', audience: null }),
    'GET /api/campaigns/c1/messages': () => Response.json([row]),
    'PUT /api/users/7/consent': (init) => { consent = JSON.parse(String(init?.body)); return Response.json({}) },
  })
  vi.stubGlobal('ResizeObserver', class { observe() {} disconnect() {} })
  vi.stubGlobal('EventSource', class {
    addEventListener(_: string, f: (e: object) => void) { setTimeout(() => f({ data: JSON.stringify(progress) })) }
    close() {}
  })
  await open('/kampanyalar/c1')
  await screen.findByText('3 mesajın 3 tanesi gönderildi')
  await userEvent.click(await screen.findByRole('button', { name: /iznini geri çek/ }))
  expect(consent).toEqual({ channel: 'sms', granted: false })
})

test('an unknown campaign is reported', async () => {
  backend({})
  await open('/kampanyalar/x')
  await screen.findByText('Kayıt bulunamadı.')
})
