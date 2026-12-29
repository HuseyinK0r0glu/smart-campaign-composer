import { useEffect, useState } from 'react'
import { api, type Campaign } from '../api'
import { fullDate, num, zone } from '../text'
import { useT } from '../i18n'
import { ApprovedTexts } from './Delivery'

const POLL = 2000

/** An approved campaign that waits for its time. It can still be cancelled. */
export function Scheduled({ campaign, onChange, reload }: { campaign: Campaign; onChange: (c: Campaign) => void; reload: () => void }) {
  const t = useT()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const at = new Date(campaign.scheduled_at!)
  const audience = campaign.audience
  const total = audience ? campaign.channels.reduce((n, ch) => n + audience[ch], 0) : 0

  // A worker starts it, so the page has to ask.
  useEffect(() => {
    const timer = setInterval(reload, POLL)
    return () => clearInterval(timer)
  }, [reload])

  async function cancel() {
    setBusy(true)
    setError('')
    try {
      onChange(await api.cancel(campaign.id, campaign.version))
    } catch (e) {
      setError((e as Error).message) // most likely it has just started
      setBusy(false)
      reload()
    }
  }

  return (
    <div className="delivery">
      <div className="field-panel scheduled">
        <h2>{at.getTime() > Date.now() ? t.scheduledFor(fullDate(at)) : t.startsSoon}</h2>
        <p className="zone">{zone(at)}</p>
        <p><strong>{t.estimate(num(total))}</strong> {t.audienceLater}</p>
        {error && <p className="error" role="alert">{error}</p>}
        <button className="secondary" onClick={cancel} disabled={busy}>{busy ? t.cancelling : t.cancelSchedule}</button>
      </div>
      <details className="sent-content" open>
        <summary>{t.approved}</summary>
        <ApprovedTexts campaign={campaign} />
      </details>
    </div>
  )
}
