import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import { api, ApiError, type Campaign } from '../api'
import { Review } from './Review'

const vars = { first_name: 'Ayşe', last_name: 'Kaya', city: 'Izmir' }
const campaign: Campaign = {
  id: 'c1', brief: 'b', status: 'draft', llm: 'mock', message: '', analysis: null, channels: ['sms', 'email'],
  content: { sms_body: 'Hi {{first_name}}', email_subject: 'Subject', email_body: 'Hello' },
  version: 1, created_at: '2026-01-01T00:00:00Z', approved_at: null, completed_at: null, rule_text: [],
  audience: { matched: 10, sms: 6, email: 8, none: 1, longest: vars, sample: [vars] }, issues: [],
}

function Harness({ initial = campaign }: { initial?: Campaign }) {
  const [c, set] = useState(initial)
  return c.status === 'sending' ? <p>sending now</p> : <Review campaign={c} onChange={set} />
}

beforeEach(() => {
  vi.spyOn(api, 'edit').mockImplementation(async (_id, version, channels, content) => ({ ...campaign, version: version + 1, channels, content }))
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
  expect(api.approve).toHaveBeenCalledExactlyOnceWith('c1', 1, { sms: 6, email: 8 })
  await screen.findByText('sending now')
})

test('an edit made right before approval is saved first, and that version is approved', async () => {
  render(<Harness />)
  await userEvent.type(screen.getByLabelText('SMS text'), '!')
  screen.getByText('Hi Ayşe!')
  await userEvent.click(button('Approve and send'))
  await userEvent.click(button('Send 14 messages'))
  await screen.findByText('sending now')
  expect(vi.mocked(api.edit).mock.lastCall?.[3].sms_body).toBe('Hi {{first_name}}!')
  expect(api.approve).toHaveBeenCalledWith('c1', 1 + vi.mocked(api.edit).mock.calls.length, { sms: 6, email: 8 })
})

test('turning a channel off changes the total', async () => {
  render(<Harness />)
  await userEvent.click(screen.getByRole('switch', { name: /SMS/ }))
  await userEvent.click(button('Approve and send'))
  button('Send 8 messages')
  expect(screen.getByRole<HTMLInputElement>('switch', { name: /Email/ }).disabled).toBe(true)
})

test('blocking issues prevent approval', () => {
  render(<Harness initial={{ ...campaign, issues: [{ field: 'sms_body', message: 'Invented link', blocking: true }] }} />)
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
  expect(api.approve).toHaveBeenLastCalledWith('c1', 1, { sms: 60, email: 8 })
})
