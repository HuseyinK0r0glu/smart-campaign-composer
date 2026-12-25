import type { CampaignStatus } from '../api'

const names: Record<CampaignStatus, string> = {
  composing: 'Hazırlanıyor', draft: 'Onay bekliyor', needs_input: 'Bilgi gerekiyor',
  failed: 'Hazırlanamadı', sending: 'Gönderiliyor', completed: 'Tamamlandı',
}

export const Status = ({ value }: { value: CampaignStatus }) => <span className={`status status-${value}`}>{names[value]}</span>
