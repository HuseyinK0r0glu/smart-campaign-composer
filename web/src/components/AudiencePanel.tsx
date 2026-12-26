import type { Analysis, Audience } from '../api'
import { num } from '../text'
import { useT } from '../i18n'

type Props = { rule?: string[][]; audience?: Audience | null; analysis?: Analysis | null }

export function AudiencePanel({ rule, audience, analysis }: Props) {
  const t = useT()
  if (!rule) {
    return <aside className="audience" aria-label={t.audience}><h2>{t.audience}</h2><div className="skeleton lines" /></aside>
  }
  return (
    <aside className="audience" aria-label={t.audience}>
      <h2>{t.audience}</h2>
      {audience && <p className="matched"><strong>{num(audience.matched)}</strong> {t.matched}</p>}
      {rule.map((group, i) => (
        <div key={i}>
          {i > 0 && <p className="or">{t.or}</p>}
          <ul className="conditions">{group.map((c) => <li key={c}>{c}</li>)}</ul>
        </div>
      ))}
      {audience && (
        <>
          <h3>{t.consent}</h3>
          <Reach label="SMS" n={audience.sms} of={audience.matched} />
          <Reach label={t.email} n={audience.email} of={audience.matched} />
          <p className="hint">
            {t.consentHint}
            {audience.none > 0 && ` ${t.noConsent(num(audience.none))}`}
          </p>
        </>
      )}
      {!!analysis?.notes?.length && (
        <>
          <h3>{t.notes}</h3>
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
