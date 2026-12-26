import { BriefForm } from '../components/BriefForm'
import { useT } from '../i18n'

export function NewPage() {
  const t = useT()
  return (
    <div className="hero">
      <div className="hero-inner">
        <h1>{t.hero}</h1>
        <BriefForm label={t.request} submit={t.prepare} examples={t.examples} />
      </div>
    </div>
  )
}
