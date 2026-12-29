import { expect, test } from 'vitest'
import { sseParser } from './api'
import { setLang } from './i18n'
import { longestLength, messageError, render, smsParts } from './text'

const vars = { first_name: 'Ayşe', last_name: 'Kaya', city: 'Izmir' }

test('render matches the backend rules', () => {
  expect(render('Hi {{first_name}} {{ last_name }}, {{city}}', vars, 'en')).toBe('Hi Ayşe Kaya, Izmir')
  expect(render('{{first_name}}', { ...vars, first_name: ' ' }, 'en')).toBe('valued customer')
  expect(render('{{first_name}}', { ...vars, first_name: '{{city}}' }, 'en')).toBe('{{city}}')
  expect(render('{{phone}}', vars, 'en')).toBe('{{phone}}')
})

test('Turkish copy uses the Turkish fallback and city names', () => {
  expect(render('{{first_name}}, {{city}}', { ...vars, first_name: '' }, 'tr')).toBe('değerli müşterimiz, İzmir')
})

test('error codes are worded in the interface language', () => {
  expect(messageError('http_503 unconfirmed')).toBe('The provider returned HTTP 503; delivery could not be confirmed')
  expect(messageError('interrupted unconfirmed')).toBe('Sending was interrupted several times; delivery could not be confirmed')
  setLang('tr')
  expect(messageError('interrupted')).toBe('Gönderim birkaç kez yarıda kesildi')
  expect(messageError('no_answer')).toBe('Sağlayıcıdan yanıt alınamadı')
  setLang('en')
  expect(messageError('Text from before')).toBe('Text from before')
})

test('length counts characters after personalization', () => {
  expect(longestLength('{{first_name}}!', vars, 'en')).toBe(5)
  expect(longestLength('s\u0327😀', vars, 'en')).toBe(2)
})

test('sms parts', () => {
  expect(smsParts('a'.repeat(160))).toBe(1)
  expect(smsParts('a'.repeat(161))).toBe(2)
  expect(smsParts('ş'.repeat(70))).toBe(1)
  expect(smsParts('ş'.repeat(71))).toBe(2)
})

test('sse parser survives any chunking and ignores comments', () => {
  const text = 'event: delta\ndata: {"text":"ş"}\n\n: keep-alive\n\nevent: done\ndata: {}\n\n'
  for (let size = 1; size <= text.length; size++) {
    const got: string[] = []
    const parse = sseParser((e, d) => got.push(`${e} ${d}`))
    for (let i = 0; i < text.length; i += size) parse(text.slice(i, i + size))
    expect(got).toEqual(['delta {"text":"ş"}', 'done {}'])
  }
})
