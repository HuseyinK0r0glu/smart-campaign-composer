import { cleanup, render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { afterEach, beforeEach, expect, test, vi } from 'vitest'
import { api, ApiError, type Campaign } from '../api'
import { Review } from './Review'

const vars = { first_name: 'Ayşe', last_name: 'Kaya', city: 'İzmir' }
const campaign: Campaign = {
  id: 'c1', brief: 'b', status: 'draft', llm: 'mock', message: '', analysis: null, channels: ['sms', 'email'],
  content: { sms_body: 'Merhaba {{first_name}}', email_subject: 'Konu', email_body: 'Selam' },
  version: 1, created_at: '2026-01-01T00:00:00Z', approved_at: null, completed_at: null, rule_text: [],
  audience: { matched: 10, sms: 6, email: 8, none: 1, longest: vars, sample: [vars] }, issues: [],
}

function Harness({ initial = campaign }: { initial?: Campaign }) {
  const [c, set] = useState(initial)
  return c.status === 'sending' ? <p>gönderiliyor</p> : <Review campaign={c} onChange={set} />
}

beforeEach(() => {
  vi.spyOn(api, 'edit').mockImplementation(async (_id, version, channels, content) => ({ ...campaign, version: version + 1, channels, content }))
  vi.spyOn(api, 'approve').mockImplementation(async () => ({ ...campaign, status: 'sending' }))
})
afterEach(() => { cleanup(); vi.restoreAllMocks() })

const button = (name: RegExp | string) => screen.getByRole('button', { name })

test('nothing is sent without a second, explicit confirmation', async () => {
  render(<Harness />)
  await userEvent.click(button('Onayla ve gönder'))
  expect(api.approve).not.toHaveBeenCalled()
  screen.getByText(/geri alınamaz/)
  await userEvent.click(button('14 mesajı gönder'))
  expect(api.approve).toHaveBeenCalledExactlyOnceWith('c1', 1)
  await screen.findByText('gönderiliyor')
})

test('an edit made right before approval is saved first, and that version is approved', async () => {
  render(<Harness />)
  await userEvent.type(screen.getByLabelText('SMS metni'), '!')
  screen.getByText('Merhaba Ayşe!')
  await userEvent.click(button('Onayla ve gönder'))
  await userEvent.click(button('14 mesajı gönder'))
  await screen.findByText('gönderiliyor')
  expect(vi.mocked(api.edit).mock.lastCall?.[3].sms_body).toBe('Merhaba {{first_name}}!')
  expect(api.approve).toHaveBeenCalledWith('c1', 1 + vi.mocked(api.edit).mock.calls.length)
})

test('turning a channel off changes the total', async () => {
  render(<Harness />)
  await userEvent.click(screen.getByRole('switch', { name: /SMS/ }))
  await userEvent.click(button('Onayla ve gönder'))
  button('8 mesajı gönder')
  expect(screen.getByRole<HTMLInputElement>('switch', { name: /E-posta/ }).disabled).toBe(true)
})

test('blocking issues prevent approval', () => {
  render(<Harness initial={{ ...campaign, issues: [{ field: 'sms_body', message: 'Bağlantı uydurma', blocking: true }] }} />)
  screen.getByText('Bağlantı uydurma')
  expect((button('Onayla ve gönder') as HTMLButtonElement).disabled).toBe(true)
})

test('a conflict is explained and nothing is approved', async () => {
  vi.mocked(api.edit).mockRejectedValue(new ApiError('Kampanya değişti', 409))
  render(<Harness />)
  await userEvent.type(screen.getByLabelText('Konu'), 'x')
  await waitFor(() => screen.getByText(/Kampanya değişti/), { timeout: 2000 })
  button('Sayfayı yenile')
  await userEvent.click(button('Onayla ve gönder')).catch(() => undefined)
  expect(api.approve).not.toHaveBeenCalled()
})
