import { BriefForm } from '../components/BriefForm'

const examples = [
  'Remind users in Istanbul who added a product to their cart in the last 30 days but did not make a purchase about our 30% discount. Keep it friendly but short.',
  'Tell women who have not made a purchase in 90 days that we have given them a 20 percent discount.',
  'Announce our weekend campaign to customers in Ankara and Izmir by SMS only.',
]

export function NewPage() {
  return (
    <div className="hero">
      <div className="hero-inner">
        <h1>Who do you want to reach, and what should they hear?</h1>
        <BriefForm label="Your campaign request" submit="Prepare campaign" examples={examples} />
      </div>
    </div>
  )
}
