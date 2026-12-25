import { BriefForm } from '../components/BriefForm'

const examples = [
  "Son 30 günde sepetine ürün ekleyip alışveriş yapmayan İstanbul'daki kullanıcılara %30 indirim hatırlatması gönder. Samimi ama kısa olsun.",
  '90 gündür alışveriş yapmayan kadın müşterilere yüzde 20 indirim tanımladığımızı haber ver.',
  "Ankara ve İzmir'deki müşterilere sadece SMS ile hafta sonu kampanyamızı duyur.",
]

export function NewPage() {
  return (
    <div className="hero">
      <div className="hero-inner">
        <h1>Kime, ne söylemek istiyorsun?</h1>
        <BriefForm label="Kampanya isteğin" submit="Kampanyayı hazırla" examples={examples} />
      </div>
    </div>
  )
}
