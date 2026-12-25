# Görsel sistem

Font ve renkler insiderone.com'un yüklenen sayfasından okundu (hesaplanmış stiller, Aralık 2026). Logo kullanılmaz.

| Rol | Değer | Kaynak |
|---|---|---|
| Başlık | Red Hat Display | site başlıkları |
| Metin | Figtree | site gövde metni |
| Mürekkep | `#261A28` | site metin rengi |
| Zemin | `#EFEBE4` | site açık zemini |
| Yüzey | `#FAFAFA` | site kart ve buton zemini |
| Gece | `#18181B` | site koyu zemini |
| Kırmızı | `#F4482B`, `#FF6126`, `#E92E2F` | site vurgusu ve gradyanı |
| Mint | `#50E9C3` | site ikincil vurgusu |

## Kurallar

- Beyaz yazı markanın turuncusunda 3.0:1 kontrastta kalır. Bu yüzden CTA aynı gradyanın koyusudur (`#D93A1C` → `#C9252B`, en az 4.5:1). Metin kırmızısı `#C4311A`.
- Kırmızı gradyan yalnızca ana eylemde ve giriş ekranının zemininde kullanılır.
- Koyu yüzey geri dönüşü olmayan anı işaretler: onay çubuğu ve gönderim paneli.
- Mint yalnızca koyu zeminde "gönderildi" anlamına gelir. Açık zeminde karşılığı `#17A684`.
- Durum yalnızca renkle anlatılmaz; yanında adı ve sayısı bulunur.
- Hareket yalnızca durum bildirir ve `prefers-reduced-motion` ile kapanır.
- Fontlar npm paketinden gelir, dış istek yapılmaz.
