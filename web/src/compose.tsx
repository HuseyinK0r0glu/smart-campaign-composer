// Holds the campaign being generated above the router, so the stream survives
// the move from the brief form to the campaign page.
import { createContext, useCallback, useContext, useState, type ReactNode } from 'react'
import { ApiError, compose, type Analysis, type Audience, type Campaign, type Channel, type Content, type CreateRequest, type LanguageMode, type Text } from './api'
import { sameVersion, type Version } from './text'

export type Live = {
  id: string
  brief: string
  audience?: Audience
  ruleText?: string[][]
  analysis?: Analysis
  channels: Channel[]
  languageMode?: LanguageMode
  texts: Text[] // in the order the model writes them
  result?: Campaign
  lost?: boolean // the connection broke; the campaign page falls back to polling
}

const empty: Content = { sms_body: '', email_subject: '', email_body: '' }

function append(texts: Text[], { field, text, ...version }: Version & { field: keyof Content; text: string }): Text[] {
  const known = texts.some((x) => sameVersion(x, version)) ? texts : [...texts, { ...version, content: empty }]
  return known.map((x) => (sameVersion(x, version) ? { ...x, content: { ...x.content, [field]: x.content[field] + text } } : x))
}

type Compose = { live?: Live; start: (request: CreateRequest, onCreated: (id: string) => void) => Promise<void> }
const Context = createContext<Compose>({ start: async () => undefined })
export const useCompose = () => useContext(Context)

export function ComposeProvider({ children }: { children: ReactNode }) {
  const [live, setLive] = useState<Live>()

  const start = useCallback(async (request: CreateRequest, onCreated: (id: string) => void) => {
    let id = ''
    const update = (f: (l: Live) => Live) => setLive((l) => (l?.id === id ? f(l) : l))
    try {
      await compose(request, (e) => {
        switch (e.event) {
          case 'campaign':
            id = e.data.id
            setLive({ id, brief: request.brief, languageMode: request.language_mode, channels: [], texts: [] })
            onCreated(id)
            break
          case 'audience':
            update((l) => ({ ...l, audience: e.data.audience, ruleText: e.data.rule_text, analysis: e.data.analysis, channels: e.data.analysis.channels }))
            break
          case 'delta':
            update((l) => ({ ...l, texts: append(l.texts, e.data) }))
            break
          case 'reset':
            update((l) => ({ ...l, texts: [] }))
            break
          case 'done':
            update((l) => ({ ...l, result: e.data }))
            break
          case 'error':
            update((l) => ({ ...l, lost: true }))
        }
      })
      update((l) => (l.result ? l : { ...l, lost: true }))
    } catch (err) {
      if (!id) throw err // nothing was created; the form shows the error
      if (!(err instanceof ApiError)) console.error(err)
      update((l) => ({ ...l, lost: true }))
    }
  }, [])

  return <Context value={{ live, start }}>{children}</Context>
}
