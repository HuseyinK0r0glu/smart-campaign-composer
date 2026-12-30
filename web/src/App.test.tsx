import { cleanup, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router'
import { afterEach, beforeAll, expect, test, vi } from 'vitest'
import type { Campaign, Message, Progress } from './api'
import { setLang } from './i18n'

beforeAll(() => {
  // Newer Chrome versions return a promise here, not undefined.
  window.scrollTo = () => Promise.resolve()
  vi.stubGlobal('ResizeObserver', class { observe() {} disconnect() {} })
  HTMLCanvasElement.prototype.getContext = () => null
})
afterEach(() => { cleanup(); setLang('en'); vi.unstubAllGlobals() })

const base: Campaign = {
  id: 'c1', brief: 'Izmir campaign', status: 'draft', llm: 'mock', message: '', analysis: { language: 'en', channels: ['sms'], notes: [] },
  channels: ['sms'], language_mode: 'single', ab_test: false, texts: [{ language: 'en', content: { sms_body: 'Hi', email_subject: '', email_body: '' } }], version: 1,
  created_at: '2026-01-01T00:00:00Z', approved_at: null, scheduled_at: null, start_problem: null, completed_at: null, rule_text: [['lives in Izmir']],
  audience: { matched: 5, sms: 3, email: 2, none: 0, groups: [{ language: 'en', sms: 3, email: 2, longest: { first_name: 'Ali', last_name: 'Kaya', city: 'Izmir' }, sample: [] }] }, issues: [],
}
const row: Message = { id: 'm1', user_id: 7, name: 'Ali Kaya', language: 'en', channel: 'sms', recipient: '+90', status: 'sent', attempts: 1, error: '', consent: true, updated_at: '' }
const progress: Progress = { status: 'completed', counts: { sms: { sent: 3 } }, variants: [], rate: [{ at: '2026-01-01T00:00:00Z', sms: 3, email: 0 }], problems: { throttled: 1 } }

function backend(routes: Record<string, (init?: RequestInit) => Response>) {
  vi.stubGlobal('fetch', async (url: string, init?: RequestInit) => {
    if (url === '/api/meta') return Response.json({ llm: 'mock', mock: true })
    return (routes[`${init?.method ?? 'GET'} ${url.split('?')[0]}`] ?? (() => Response.json({ error: 'Not found.' }, { status: 404 })))(init)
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
    ['delta', { language: 'en', field: 'sms_body', text: 'Hi' }],
    ['done', base],
  ]
  let asked: unknown
  backend({ 'POST /api/campaigns': (init) => {
    asked = JSON.parse(String(init?.body))
    return new Response(events.map(([e, d]) => `event: ${e}\ndata: ${JSON.stringify(d)}\n\n`).join(''))
  } })
  await open('/')
  await userEvent.type(screen.getByLabelText('Your campaign request'), 'Share the news with users in Izmir')
  expect(screen.getByRole<HTMLInputElement>('radio', { name: /One for everyone/ }).checked).toBe(true)
  await userEvent.click(screen.getByRole('radio', { name: /Each recipient/ }))
  await userEvent.click(screen.getByRole('checkbox', { name: /A\/B test/ }))
  await userEvent.click(screen.getByRole('button', { name: 'Prepare campaign' }))
  await screen.findByRole('button', { name: 'Approve and send' })
  expect(asked).toEqual({ brief: 'Share the news with users in Izmir', language_mode: 'recipient', ab_test: true })
  screen.getByText('lives in Izmir')
  expect(screen.getByLabelText<HTMLTextAreaElement>('SMS text').value).toBe('Hi')
})

test('a rejected brief keeps the text and explains why', async () => {
  backend({ 'POST /api/campaigns': () => Response.json({ error: 'The server is busy.' }, { status: 500 }) })
  await open('/')
  const box = screen.getByLabelText<HTMLTextAreaElement>('Your campaign request')
  await userEvent.type(box, 'A campaign for Ankara')
  await userEvent.click(screen.getByRole('button', { name: 'Prepare campaign' }))
  await screen.findByText('The server is busy.')
  expect(box.value).toBe('A campaign for Ankara')
})

test('a question from the AI leads back to the brief', async () => {
  backend({ 'GET /api/campaigns/c1': () => Response.json({ ...base, status: 'needs_input', message: 'Who for?', rule_text: [], audience: null }) })
  await open('/campaigns/c1')
  await screen.findByText('Who for?')
  expect(screen.getByLabelText<HTMLTextAreaElement>('Edit the brief').value).toBe(base.brief)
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
  await open('/campaigns/c1')
  await screen.findByText('3 of 3 messages sent')
  await userEvent.click(await screen.findByRole('button', { name: /Withdraw SMS consent/ }))
  expect(consent).toEqual({ channel: 'sms', granted: false })
})

test('an unknown campaign is reported', async () => {
  backend({})
  await open('/campaigns/x')
  await screen.findByText('Not found.')
})

test('switching the language reloads the texts but keeps unsaved edits', async () => {
  const asked: string[] = []
  backend({ 'GET /api/campaigns/c1': (init) => {
    const lang = (init?.headers as Record<string, string>)['Accept-Language']!
    asked.push(lang)
    return Response.json({ ...base, rule_text: [[lang === 'tr' ? 'şehri İzmir olan' : 'lives in Izmir']] })
  } })
  await open('/campaigns/c1')
  await screen.findByText('lives in Izmir')
  await userEvent.type(screen.getByLabelText('SMS text'), '!')
  await userEvent.click(screen.getByRole('button', { name: 'Türkçe' }))
  await screen.findByText('şehri İzmir olan')
  expect(screen.getByLabelText<HTMLTextAreaElement>('SMS metni').value).toBe('Hi!')
  screen.getByRole('button', { name: 'Onayla ve gönder' })
  expect(asked).toEqual(['en', 'tr'])
  expect(document.documentElement.lang).toBe('tr')
  expect(localStorage.getItem('lang')).toBe('tr')
})

test('the campaign list is filtered and sorted by the server', async () => {
  const asked: string[] = []
  vi.stubGlobal('fetch', async (url: string) => {
    if (url === '/api/meta') return Response.json({ llm: 'mock', mock: true })
    asked.push(url.split('?')[1] ?? '')
    const campaigns = url.includes('q=x') ? [] : [{ id: 'c1', brief: 'Izmir campaign', status: 'completed', created_at: base.created_at, scheduled_at: null, total: 5, sent: 4 }]
    return Response.json({ campaigns, counts: { completed: 1, draft: 2 }, page_size: 25 })
  })
  await open('/campaigns')
  await screen.findByRole('link', { name: 'Izmir campaign' })
  screen.getByText('4 / 5 sent')
  expect(screen.getByRole('columnheader', { name: 'Created' }).getAttribute('aria-sort')).toBe('descending')

  await userEvent.click(screen.getByRole('button', { name: 'Status' }))
  expect(asked.at(-1)).toBe('sort=status&order=asc')
  await userEvent.click(screen.getByRole('button', { name: 'Status' }))
  expect(asked.at(-1)).toBe('sort=status&order=desc')
  await userEvent.click(screen.getByRole('button', { name: /Awaiting approval/ }))
  expect(asked.at(-1)).toContain('status=draft')
  await userEvent.selectOptions(screen.getByLabelText('Created', { selector: 'select' }), 'Last 7 days')
  expect(asked.at(-1)).toContain('days=7')
  await userEvent.type(screen.getByLabelText('Search briefs'), 'x')
  await screen.findByText('No campaigns match these filters.')
  await userEvent.click(screen.getByRole('button', { name: 'Clear filters' }))
  await screen.findByRole('link', { name: 'Izmir campaign' })
  expect(asked.at(-1)).toBe('')
})

test('a scheduled campaign shows its time and zone, and can be cancelled into a draft', async () => {
  const at = new Date(Date.now() + 86_400_000)
  let cancelled: unknown
  backend({
    'GET /api/campaigns/c1': () => Response.json({ ...base, status: 'scheduled', scheduled_at: at.toISOString() }),
    'POST /api/campaigns/c1/cancel': (init) => { cancelled = JSON.parse(String(init?.body)); return Response.json({ ...base, version: 2 }) },
  })
  await open('/campaigns/c1')
  await screen.findByText(/Sending starts on/)
  screen.getByText(new RegExp(`${Intl.DateTimeFormat().resolvedOptions().timeZone}, GMT`))
  await userEvent.click(screen.getByRole('button', { name: 'Cancel and edit' }))
  await screen.findByRole('button', { name: 'Approve and send' })
  expect(cancelled).toEqual({ version: 1 })
})

test('cancelling too late is explained', async () => {
  let started = false
  backend({
    'GET /api/campaigns/c1': () => Response.json({ ...base, status: 'scheduled', scheduled_at: '2026-01-01T00:00:00Z' }),
    'POST /api/campaigns/c1/cancel': () => { started = true; return Response.json({ error: 'Sending has already started.' }, { status: 409 }) },
  })
  await open('/campaigns/c1')
  await userEvent.click(await screen.findByRole('button', { name: 'Cancel and edit' }))
  await screen.findByText('Sending has already started.')
  expect(started).toBe(true)
})

test('an A/B test shows delivery per variant and claims no winner', async () => {
  backend({ 'GET /api/campaigns/c1': () => Response.json({ ...base, status: 'completed', ab_test: true, audience: null }), 'GET /api/campaigns/c1/messages': () => Response.json([]) })
  vi.stubGlobal('ResizeObserver', class { observe() {} disconnect() {} })
  vi.stubGlobal('EventSource', class {
    addEventListener(_: string, f: (e: object) => void) {
      const variants = [{ variant: 'a', people: 2, counts: { sms: { sent: 1, skipped: 1 } } }, { variant: 'b', people: 1, counts: { sms: { sent: 1 } } }]
      setTimeout(() => f({ data: JSON.stringify({ ...progress, variants }) }))
    }
    close() {}
  })
  await open('/campaigns/c1')
  const rows = (await screen.findByRole('region', { name: 'Delivery by variant' })).querySelectorAll('tbody tr')
  expect([...rows].map((r) => [...r.querySelectorAll('td')].map((d) => d.textContent))).toEqual([['A', '2', '1 / 2', '1', '0', '0'], ['B', '1', '1 / 1', '0', '0', '0']])
  screen.getByText(/no opens or clicks/)
})
