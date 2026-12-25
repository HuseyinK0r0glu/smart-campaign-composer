import { expect, test } from 'vitest'
import { sseParser } from './api'
import { longestLength, render, smsParts } from './text'

const vars = { first_name: 'Ayşe', last_name: 'Kaya', city: 'İzmir' }

test('render matches the backend rules', () => {
  expect(render('Merhaba {{first_name}} {{ last_name }}, {{city}}', vars)).toBe('Merhaba Ayşe Kaya, İzmir')
  expect(render('{{first_name}}', { ...vars, first_name: ' ' })).toBe('değerli müşterimiz')
  expect(render('{{first_name}}', { ...vars, first_name: '{{city}}' })).toBe('{{city}}')
  expect(render('{{phone}}', vars)).toBe('{{phone}}')
})

test('length counts characters after personalization', () => {
  expect(longestLength('{{first_name}}!', vars)).toBe(5)
  expect(longestLength('s\u0327😀', vars)).toBe(2)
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
