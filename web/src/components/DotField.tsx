import { useEffect, useRef } from 'react'
import type { MessageStatus } from '../api'

const ORDER: MessageStatus[] = ['sent', 'skipped', 'failed', 'unknown', 'sending', 'retrying', 'queued']
const MAX_DOTS = 1500
const PITCH = 11
const SIZE = 7

/** One dot per message, coloured by status. Above MAX_DOTS a dot stands for several. */
export function DotField({ counts }: { counts: Partial<Record<MessageStatus, number>> }) {
  const canvas = useRef<HTMLCanvasElement>(null)
  const total = ORDER.reduce((a, k) => a + (counts[k] ?? 0), 0)
  const per = Math.max(1, Math.ceil(total / MAX_DOTS))
  const dots = Math.ceil(total / per)

  useEffect(() => {
    const el = canvas.current!
    const draw = () => {
      const width = el.clientWidth
      const ctx = el.getContext('2d')
      if (!ctx || !width) return
      const cols = Math.max(1, Math.floor((width + PITCH - SIZE) / PITCH))
      const height = Math.ceil(dots / cols) * PITCH
      const scale = window.devicePixelRatio || 1
      el.width = width * scale
      el.height = height * scale
      el.style.height = `${height}px`
      ctx.scale(scale, scale)
      const style = getComputedStyle(el)
      let seen = 0
      let i = 0
      for (const k of ORDER) {
        seen += counts[k] ?? 0
        const until = Math.ceil(seen / per)
        ctx.fillStyle = ctx.strokeStyle = style.getPropertyValue(`--${k}`)
        for (; i < until; i++) {
          const x = (i % cols) * PITCH
          const y = Math.floor(i / cols) * PITCH
          ctx.beginPath()
          if (k === 'skipped' || k === 'unknown') {
            ctx.roundRect(x + 0.75, y + 0.75, SIZE - 1.5, SIZE - 1.5, 1.5)
            ctx.lineWidth = 1.5
            ctx.stroke()
          } else {
            ctx.roundRect(x, y, SIZE, SIZE, 2)
            ctx.fill()
          }
        }
      }
    }
    draw()
    const watch = new ResizeObserver(draw)
    watch.observe(el)
    return () => watch.disconnect()
  }, [counts, dots, per])

  return (
    <>
      <canvas ref={canvas} className="dots" aria-hidden="true" />
      <p className="scale">{per === 1 ? 'Her kare bir mesaj' : `Her kare ${per} mesaj`}</p>
    </>
  )
}
