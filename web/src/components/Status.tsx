import type { CampaignStatus } from '../api'
import { useT } from '../i18n'

export const Status = ({ value }: { value: CampaignStatus }) => <span className={`status status-${value}`}>{useT().status[value]}</span>
