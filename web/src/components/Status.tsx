import type { CampaignStatus } from '../api'

const names: Record<CampaignStatus, string> = {
  composing: 'Preparing', draft: 'Awaiting approval', needs_input: 'Needs input',
  failed: 'Could not prepare', sending: 'Sending', completed: 'Completed',
}

export const Status = ({ value }: { value: CampaignStatus }) => <span className={`status status-${value}`}>{names[value]}</span>
