import type { ReactNode } from 'react'
import type { CampaignStatus, Channel } from '../api'
import { useT } from '../i18n'
import { Icon } from './Icon'

const icons: Record<CampaignStatus, ReactNode> = {
  composing: <path d="M12 3v3M12 18v3M3 12h3M18 12h3M5.6 5.6l2.2 2.2M16.2 16.2l2.2 2.2M5.6 18.4l2.2-2.2M16.2 7.8l2.2-2.2" />,
  draft: <><circle cx="12" cy="12" r="9" /><path d="M12 7v5l3 2" /></>,
  needs_input: <><path d="M20 15a2 2 0 0 1-2 2H9l-5 4V6a2 2 0 0 1 2-2h12a2 2 0 0 1 2 2z" /><path d="M12 7.5v3.5M12 14h.01" /></>,
  failed: <path d="M6 6l12 12M18 6L6 18" />,
  scheduled: <><rect x="4" y="5" width="16" height="15" rx="2.5" /><path d="M4 10h16M8.5 3v4M15.5 3v4" /></>,
  sending: <path d="M21 3L10 14M21 3l-7 18-4-7-7-4z" />,
  completed: <path d="M4.5 12.5l5 5 10-11" />,
}

const channelIcons: Record<Channel, ReactNode> = {
  sms: <><path d="M20 15a2 2 0 0 1-2 2H9l-5 4V6a2 2 0 0 1 2-2h12a2 2 0 0 1 2 2z" /><path d="M8.5 10.5h.01M12 10.5h.01M15.5 10.5h.01" /></>,
  email: <><rect x="3" y="5" width="18" height="14" rx="2.5" /><path d="M4 7.5l8 6 8-6" /></>,
}

export const ChannelIcon = ({ value }: { value: Channel }) => <Icon>{channelIcons[value]}</Icon>

export const StatusIcon = ({ value }: { value: CampaignStatus }) => <Icon>{icons[value]}</Icon>

export const Status = ({ value }: { value: CampaignStatus }) => (
  <span className={`status status-${value}`}><StatusIcon value={value} />{useT().status[value]}</span>
)
