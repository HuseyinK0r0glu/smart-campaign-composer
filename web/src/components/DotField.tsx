import { useEffect, useRef } from 'react'
import type { MessageStatus } from '../api'

const ORDER: MessageStatus[] = ['sent', 'skipped', 'failed', 'unknown', 'sending', 'retrying', 'queued']
const MAX_DOTS = 1500

/** One dot per message, coloured by status. Above MAX_DOTS a dot stands for several. */
export function DotField({ counts }: { counts: Partial<Record<MessageStatus, number>> }) {
  const canvas = useRef<HTMLCanvasElement>(null)
  const total = ORDER.reduce((a, k) => a + (counts[k] ?? 0), 0)
  const per = Math.max(1, Math.ceil(total / MAX_DOTS))
  const dots = Math.ceil(total / per)
  const [pitch, size] = dots <= 400 ? [16, 11] : [11, 7]

  useEffect(() => {
    const el = canvas.current!
    const draw = () => {
      const width = el.clientWidth
      const ctx = el.getContext('2d')
      if (!ctx || !width) return
      const cols = Math.max(1, Math.floor((width + pitch - size) / pitch))
      const height = Math.ceil(dots / cols) * pitch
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
          const x = (i % cols) * pitch
          const y = Math.floor(i / cols) * pitch
          ctx.beginPath()
          if (k === 'skipped' || k === 'unknown') {
            ctx.roundRect(x + 0.75, y + 0.75, size - 1.5, size - 1.5, 1.5)
            ctx.lineWidth = 1.5
            ctx.stroke()
          } else {
            ctx.roundRect(x, y, size, size, 2)
            ctx.fill()
          }
        }
      }
    }
    draw()
    const watch = new ResizeObserver(draw)
    watch.observe(el)
    return () => watch.disconnect()
  }, [counts, dots, per, pitch, size])

  return (
    <>
      <canvas ref={canvas} className="dots" aria-hidden="true" />
      <p className="scale">{per === 1 ? 'Each square is one message' : `Each square is ${per} messages`}</p>
    </>
  )
}
