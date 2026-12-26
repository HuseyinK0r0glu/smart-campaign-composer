import { useT } from '../i18n'

const LIMIT = 100
const SECONDS = 60
const H = 56

/** Requests per second over the last minute of sending, against the limit. */
export function RateChart({ points }: { points: { at: string; n: number }[] }) {
  const t = useT()
  if (points.length === 0) return null
  const end = Date.parse(points[points.length - 1]!.at)
  const bars = points.map((p) => ({ x: SECONDS - 1 - Math.round((end - Date.parse(p.at)) / 1000), n: p.n })).filter((b) => b.x >= 0 && b.n > 0)
  const peak = Math.max(0, ...bars.map((b) => b.n))
  const y = (n: number) => H - (n / LIMIT) * (H - 6)
  return (
    <figure className="rate">
      <figcaption>{t.rate}<span>{t.ratePeak(peak, LIMIT)}</span></figcaption>
      <svg viewBox={`0 0 ${SECONDS * 5} ${H}`} preserveAspectRatio="none" role="img" aria-label={t.rateLabel(peak, LIMIT)}>
        {bars.map((b) => <rect key={b.x} x={b.x * 5} width={4} y={y(b.n)} height={H - y(b.n)}><title>{b.n} {t.requests}</title></rect>)}
        <line x1={0} x2={SECONDS * 5} y1={y(LIMIT)} y2={y(LIMIT)} vectorEffect="non-scaling-stroke" />
      </svg>
    </figure>
  )
}
