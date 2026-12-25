// Holds the campaign being generated above the router, so the stream survives
// the move from the brief form to the campaign page.
import { createContext, useCallback, useContext, useState, type ReactNode } from 'react'
import { ApiError, compose, type Analysis, type Audience, type Campaign, type Channel, type Content } from './api'

export type Live = {
  id: string
  brief: string
  audience?: Audience
  ruleText?: string[][]
  analysis?: Analysis
  channels: Channel[]
  content: Content
  result?: Campaign
  lost?: boolean // the connection broke; the campaign page falls back to polling
}

const empty: Content = { sms_body: '', email_subject: '', email_body: '' }

type Compose = { live?: Live; start: (brief: string, onCreated: (id: string) => void) => Promise<void> }
const Context = createContext<Compose>({ start: async () => undefined })
export const useCompose = () => useContext(Context)

export function ComposeProvider({ children }: { children: ReactNode }) {
  const [live, setLive] = useState<Live>()

  const start = useCallback(async (brief: string, onCreated: (id: string) => void) => {
    let id = ''
    const update = (f: (l: Live) => Live) => setLive((l) => (l?.id === id ? f(l) : l))
    try {
      await compose(brief, (e) => {
        switch (e.event) {
          case 'campaign':
            id = e.data.id
            setLive({ id, brief, channels: [], content: empty })
            onCreated(id)
            break
          case 'audience':
            update((l) => ({ ...l, audience: e.data.audience, ruleText: e.data.rule_text, analysis: e.data.analysis, channels: e.data.analysis.channels }))
            break
          case 'delta':
            update((l) => ({ ...l, content: { ...l.content, [e.data.field]: l.content[e.data.field] + e.data.text } }))
            break
          case 'reset':
            update((l) => ({ ...l, content: empty }))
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
