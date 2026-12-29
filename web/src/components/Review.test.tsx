import { cleanup, render, screen, waitFor } from '@testing-library/react'
import { fireEvent } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import { api, ApiError, type Campaign } from '../api'
import { Review } from './Review'

const vars = { first_name: 'Ayşe', last_name: 'Kaya', city: 'Izmir' }
const campaign: Campaign = {
  id: 'c1', brief: 'b', status: 'draft', llm: 'mock', message: '', analysis: null, channels: ['sms', 'email'],
  language_mode: 'single', ab_test: false, texts: [{ language: 'en', content: { sms_body: 'Hi {{first_name}}', email_subject: 'Subject', email_body: 'Hello' } }],
  version: 1, created_at: '2026-01-01T00:00:00Z', approved_at: null, scheduled_at: null, start_problem: null, completed_at: null, rule_text: [],
  audience: { matched: 10, sms: 6, email: 8, none: 1, groups: [{ language: 'en', sms: 6, email: 8, longest: vars, sample: [vars] }] }, issues: [],
}

function Harness({ initial = campaign }: { initial?: Campaign }) {
  const [c, set] = useState(initial)
  return c.status === 'sending' ? <p>sending now</p> : <Review campaign={c} onChange={set} />
}

beforeEach(() => {
  vi.spyOn(api, 'edit').mockImplementation(async (_id, version, channels, texts) => ({ ...campaign, version: version + 1, channels, texts }))
  vi.spyOn(api, 'approve').mockImplementation(async () => ({ ...campaign, status: 'sending' }))
})
afterEach(() => { cleanup(); vi.restoreAllMocks() })

const button = (name: RegExp | string) => screen.getByRole('button', { name })

test('nothing is sent without a second, explicit confirmation', async () => {
  render(<Harness />)
  await userEvent.click(button('Approve and send'))
  expect(api.approve).not.toHaveBeenCalled()
  screen.getByText(/cannot be undone/)
  await userEvent.click(button('Send 14 messages'))
  expect(api.approve).toHaveBeenCalledExactlyOnceWith('c1', 1, { sms: 6, email: 8 }, undefined)
  await screen.findByText('sending now')
})

test('an edit made right before approval is saved first, and that version is approved', async () => {
  render(<Harness />)
  await userEvent.type(screen.getByLabelText('SMS text'), '!')
  screen.getByText('Hi Ayşe!')
  await userEvent.click(button('Approve and send'))
  await userEvent.click(button('Send 14 messages'))
  await screen.findByText('sending now')
  expect(vi.mocked(api.edit).mock.lastCall?.[3][0]!.content.sms_body).toBe('Hi {{first_name}}!')
  expect(api.approve).toHaveBeenCalledWith('c1', 1 + vi.mocked(api.edit).mock.calls.length, { sms: 6, email: 8 }, undefined)
})

test('turning a channel off changes the total', async () => {
  render(<Harness />)
  await userEvent.click(screen.getByRole('switch', { name: /SMS/ }))
  await userEvent.click(button('Approve and send'))
  button('Send 8 messages')
  expect(screen.getByRole<HTMLInputElement>('switch', { name: /Email/ }).disabled).toBe(true)
})

test('blocking issues prevent approval', () => {
  render(<Harness initial={{ ...campaign, issues: [{ language: 'en', field: 'sms_body', message: 'Invented link', blocking: true }] }} />)
  screen.getByText('Invented link')
  expect((button('Approve and send') as HTMLButtonElement).disabled).toBe(true)
})

test('a conflict is explained and nothing is approved', async () => {
  vi.mocked(api.edit).mockRejectedValue(new ApiError('The campaign changed', 409))
  render(<Harness />)
  await userEvent.type(screen.getByLabelText('Subject'), 'x')
  await waitFor(() => screen.getByText(/The campaign changed/), { timeout: 2000 })
  button('Refresh the page')
  await userEvent.click(button('Approve and send')).catch(() => undefined)
  expect(api.approve).not.toHaveBeenCalled()
})

test('a changed audience is shown and has to be confirmed again', async () => {
  const audience = { ...campaign.audience!, sms: 60 }
  vi.mocked(api.approve).mockRejectedValueOnce(new ApiError('The audience changed', 409, undefined, { sms: 60, email: 8 }))
  vi.spyOn(api, 'get').mockResolvedValue({ ...campaign, audience })
  render(<Harness />)
  await userEvent.click(button('Approve and send'))
  await userEvent.click(button('Send 14 messages'))
  await screen.findByText('The audience changed')
  expect(screen.queryByRole('button', { name: 'Refresh the page' })).toBeNull()
  await userEvent.click(button('Approve and send'))
  await userEvent.click(button('Send 68 messages'))
  await screen.findByText('sending now')
  expect(api.approve).toHaveBeenLastCalledWith('c1', 1, { sms: 60, email: 8 }, undefined)
})

const both: Campaign = {
  ...campaign, language_mode: 'recipient',
  texts: [campaign.texts[0]!, { language: 'tr', content: { sms_body: 'Selam {{first_name}}, {{city}}', email_subject: 'Konu', email_body: 'Merhaba' } }],
  audience: { ...campaign.audience!, groups: [
    { language: 'en', sms: 2, email: 3, longest: vars, sample: [vars] },
    { language: 'tr', sms: 4, email: 5, longest: { ...vars, first_name: '' }, sample: [{ ...vars, first_name: '' }] },
  ] },
}

test('each version is shown to its own people, edited alone and saved with the other', async () => {
  render(<Harness initial={both} />)
  screen.getByText('Hi Ayşe')
  await userEvent.click(button(/Turkish.*4 SMS · 5 Email/))
  screen.getByText('Selam değerli müşterimiz, İzmir')
  screen.getByText('To 4 people')
  await userEvent.type(screen.getByLabelText('SMS text'), '!')
  await userEvent.click(button('Approve and send'))
  await userEvent.click(button('Send 14 messages'))
  await screen.findByText('sending now')
  expect(vi.mocked(api.edit).mock.lastCall?.[3].map((x) => x.content.sms_body)).toEqual(['Hi {{first_name}}', 'Selam {{first_name}}, {{city}}!'])
})

test('a problem in the version that is not on screen blocks approval and is marked', async () => {
  render(<Harness initial={{ ...both, issues: [{ language: 'tr', field: 'sms_body', message: 'Too long', blocking: true }] }} />)
  expect(screen.queryByText('Too long')).toBeNull()
  expect((button('Approve and send') as HTMLButtonElement).disabled).toBe(true)
  await userEvent.click(button(/Turkish.*Has a problem/))
  screen.getByText('Too long')
})

test('a later time is chosen in the local zone; a past one is refused', async () => {
  render(<Harness />)
  await userEvent.click(button('Schedule'))
  const input = screen.getByLabelText('Sending time')
  fireEvent.change(input, { target: { value: '2020-01-01T10:00' } })
  screen.getByText('Choose a time in the future.')
  expect((button('Schedule 14 messages') as HTMLButtonElement).disabled).toBe(true)
  const year = new Date().getFullYear() + 1
  fireEvent.change(input, { target: { value: `${year}-03-05T10:30` } })
  await userEvent.click(button('Schedule 14 messages'))
  expect(vi.mocked(api.approve).mock.lastCall?.[3]).toEqual(new Date(year, 2, 5, 10, 30))
})

test('a campaign that could not start says why', () => {
  render(<Harness initial={{ ...campaign, start_problem: 'nobody' }} />)
  screen.getByText(/nobody in the audience could be contacted/)
})

test('variants are edited apart, also in the same language', async () => {
  const content = campaign.texts[0]!.content
  const group = campaign.audience!.groups[0]!
  const initial: Campaign = { ...campaign, ab_test: true,
    texts: [{ language: 'en', variant: 'a', content }, { language: 'en', variant: 'b', content: { ...content, sms_body: 'Hello from B' } }],
    audience: { ...campaign.audience!, groups: [{ ...group, variant: 'a', sms: 3, email: 4 }, { ...group, variant: 'b', sms: 3, email: 4 }] },
    issues: [{ language: 'en', variant: 'b', field: 'sms_body', message: 'Same text', blocking: false }] }
  vi.mocked(api.edit).mockImplementation(async (_id, version, channels, texts) => ({ ...initial, version: version + 1, channels, texts }))
  render(<Harness initial={initial} />)
  expect(screen.queryByText('Same text')).toBeNull()
  await userEvent.click(button(/Variant B.*3 SMS/))
  screen.getByText('Same text')
  await userEvent.type(screen.getByLabelText('SMS text'), '!')
  await waitFor(() => expect(api.edit).toHaveBeenCalled(), { timeout: 2000 })
  expect(vi.mocked(api.edit).mock.lastCall?.[3].map((x) => [x.variant, x.content.sms_body])).toEqual([['a', 'Hi {{first_name}}'], ['b', 'Hello from B!']])
})
