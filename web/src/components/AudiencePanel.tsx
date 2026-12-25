import type { Analysis, Audience } from '../api'
import { num } from '../text'

type Props = { rule?: string[][]; audience?: Audience | null; analysis?: Analysis | null }

export function AudiencePanel({ rule, audience, analysis }: Props) {
  if (!rule) {
    return <aside className="audience" aria-label="Kitle"><h2>Kitle</h2><div className="skeleton lines" /></aside>
  }
  return (
    <aside className="audience" aria-label="Kitle">
      <h2>Kitle</h2>
      {audience && <p className="matched"><strong>{num(audience.matched)}</strong> kişi eşleşti</p>}
      {rule.map((group, i) => (
        <div key={i}>
          {i > 0 && <p className="or">ya da</p>}
          <ul className="conditions">{group.map((c) => <li key={c}>{c}</li>)}</ul>
        </div>
      ))}
      {audience && (
        <>
          <h3>İletişim izni</h3>
          <Reach label="SMS" n={audience.sms} of={audience.matched} />
          <Reach label="E-posta" n={audience.email} of={audience.matched} />
          <p className="hint">
            İzni olmayana o kanaldan mesaj gitmez.
            {audience.none > 0 && ` ${num(audience.none)} kişi hiçbir kanala izin vermediği için dışarıda.`}
          </p>
        </>
      )}
      {!!analysis?.notes?.length && (
        <>
          <h3>AI'ın notları</h3>
          <ul className="notes">{analysis.notes.map((n) => <li key={n}>{n}</li>)}</ul>
        </>
      )}
    </aside>
  )
}

const Reach = ({ label, n, of }: { label: string; n: number; of: number }) => (
  <div className="reach">
    <span>{label}</span><span>{num(n)}</span>
    <div className="track"><div style={{ width: `${of ? (100 * n) / of : 0}%` }} /></div>
  </div>
)
