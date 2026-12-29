import { useCallback, useEffect, useRef, useState } from 'react'
import { Link, useParams } from 'react-router'
import { api, type Campaign } from '../api'
import { AudiencePanel } from '../components/AudiencePanel'
import { BriefForm } from '../components/BriefForm'
import { Delivery } from '../components/Delivery'
import { Drafting } from '../components/Drafting'
import { Review } from '../components/Review'
import { Scheduled } from '../components/Scheduled'
import { Icon } from '../components/Icon'
import { Status } from '../components/Status'
import { useCompose } from '../compose'
import { when } from '../text'
import { useLang, useT } from '../i18n'

export function CampaignPage() {
  const { id = '' } = useParams()
  return <CampaignView key={id} id={id} />
}

function CampaignView({ id }: { id: string }) {
  const t = useT()
  const lang = useLang()
  const { live: any } = useCompose()
  const live = any?.id === id ? any : undefined
  const streaming = !!live && !live.result && !live.lost
  const [loaded, setLoaded] = useState<Campaign>()
  const [error, setError] = useState('')
  const campaign = loaded ?? live?.result

  const load = useCallback(() => {
    setError('')
    api.get(id).then(setLoaded, (e: Error) => setError(e.message))
  }, [id])

  // While streaming, the events carry everything. Otherwise read the stored
  // state, and poll if generation is still running elsewhere (after a reload).
  const waiting = campaign?.status === 'composing'
  useEffect(() => {
    if (streaming || (campaign && !waiting)) return
    if (!waiting) return load()
    const t = setInterval(load, 1500)
    return () => clearInterval(t)
  }, [streaming, campaign, waiting, load])

  // The backend words the rule and the problems, so a language change reloads
  // them. Edits in progress live in Review and are not touched.
  const shown = useRef(lang)
  useEffect(() => {
    if (streaming || shown.current === lang) return
    shown.current = lang
    load()
  }, [lang, streaming, load])

  if (error && !campaign) {
    return <div className="page"><h1>{t.cannotOpen}</h1><div className="notice bad" role="alert"><p>{error}</p><button className="secondary" onClick={load}>{t.tryAgain}</button></div></div>
  }
  const brief = campaign?.brief ?? live?.brief
  if (!brief) return <div className="page"><div className="skeleton rows" aria-label={t.loading} /></div>

  const status = campaign?.status ?? 'composing'
  const rule = campaign?.rule_text ?? live?.ruleText
  const showAudience = status === 'composing' || !!rule?.length

  return (
    <>
      <header className="band campaign-head">
        <div className="band-inner">
          <Link to="/campaigns" className="back"><Icon><path d="M19 12H5M11 6l-6 6 6 6" /></Icon>{t.campaigns}</Link>
          <h1 className="brief-text">{brief}</h1>
          <div className="campaign-line">
            <Status value={status} />
            {campaign && <time dateTime={campaign.created_at}>{when(campaign.created_at)}</time>}
          </div>
        </div>
      </header>
      <div className="page campaign">
        {status === 'needs_input' || status === 'failed' ? (
          <section className="again">
            <div className={status === 'failed' ? 'notice bad' : 'notice'} role="status"><p>{campaign?.message}</p></div>
            <BriefForm initial={brief} initialMode={campaign?.language_mode} initialTest={campaign?.ab_test} label={t.editBrief} submit={t.prepareAgain} />
          </section>
        ) : (
          <div className="workspace">
            {showAudience && (
              <AudiencePanel rule={rule} audience={campaign ? campaign.audience : live?.audience} analysis={campaign?.analysis ?? live?.analysis} />
            )}
            <div className="stage">
              {status === 'composing' && <Drafting live={live} />}
              {status === 'draft' && campaign && <Review campaign={campaign} onChange={setLoaded} />}
              {status === 'scheduled' && campaign && <Scheduled campaign={campaign} onChange={setLoaded} reload={load} />}
              {(status === 'sending' || status === 'completed') && campaign && <Delivery campaign={campaign} onFinished={load} />}
            </div>
          </div>
        )}
      </div>
    </>
  )
}
