# Campaign Composer

Pazarlamacının doğal dille yazdığı kampanya isteğini hedef kitleye ve SMS/e-posta metnine çevirir, onaya sunar, gönderir ve sonucu canlı gösterir. Alıcılar ve sağlayıcı sahtedir; gerçek kimseye mesaj gitmez.

## Kurulum

Gereken tek şey Docker (Compose v2).

```sh
docker compose up
```

Ardından http://localhost:8088 adresini aç. `.env` gerekmez: API anahtarı yoksa uygulama mock LLM ile çalışır ve bunu üst çubukta yazar. İlk açılışta 5.000 sahte kullanıcı oluşturulur. Port doluysa `WEB_PORT=9000 docker compose up`.

Gerçek Claude ile çalıştırmak için `.env.example` dosyasını `.env` olarak kopyala ve `ANTHROPIC_API_KEY` değerini gir. Varsayılan model `claude-opus-5-6`, Anthropic tarafında 30 günlük veri saklama gerektirir. Kuruluşun sıfır veri saklama kullanıyorsa `ANTHROPIC_MODEL=claude-opus-5-5` yaz.

## Testler

```sh
make test   # tüm testler; yalnızca Docker gerekir
make eval   # AI doğruluk ölçümü
```

İlk `make test` bağımlılıkları indirip derlediği için birkaç dakika sürebilir.

Başlıca senaryolar:

| Konu | Test |
|---|---|
| 3 worker, hatalı sağlayıcı: mükerrer yok, kayıp yok, sınır aşılmıyor | `delivery/TestManyWorkersWithFaultyProvider` |
| Gönderdikten sonra çöken worker | `delivery/TestCrashAfterSendDoesNotDeliverTwice` |
| Onaydan sonra geri çekilen izin | `delivery/TestConsentWithdrawnWhileWorkerHoldsMessage` |
| `Retry-After`, saniye ve HTTP tarihi | `delivery/Test429PausesTheChannelAndKeepsTheBudget` |
| Aynı anda 10 onay | `campaign/TestConcurrentApprovalsQueueOnce` |
| Kural dili dışındaki her çıktı reddediliyor | `segment/TestParseRejectsAnythingOutsideTheLanguage` |
| Brief'ten teslimata HTTP üzerinden tam akış | `httpapi/TestWholeFlow` |

## Mimari

```
tarayıcı ── web (nginx, React) ── api ──┬── Claude veya mock LLM
                                        │
                                    Postgres  (kullanıcılar, kampanyalar, kuyruk, hız sınırı)
                                        │
                                   worker × 2 ── mock-provider
```

1. **Brief → kitle.** Model bir kural (JSON) üretir. Backend kuralı doğrular, parametreli SQL'e çevirir ve izinlere göre kişi sayısını hesaplar.
2. **Kitle → metin.** Metinler stream edilir, limitler ve brief'e sadakat denetlenir. Sorun varsa modele bir kez düzelttirilir.
3. **Onay.** Pazarlamacı düzenler ve gördüğü sürümü onaylar. Alıcılar ve kişiselleştirilmiş metinler tek transaction'da kuyruğa yazılır.
4. **Gönderim.** Worker'lar ortak hız sınırıyla gönderir; hata, 429 ve kopan bağlantıları yönetir.
5. **Takip.** Durum SSE ile ekrana akar. Alıcı tablosundan izin geri çekilerek davranış denenebilir.

Kararların nedenleri: [DECISIONS.md](DECISIONS.md). Kod yapısı ve kurallar: [CLAUDE.md](CLAUDE.md).

| Uç | İçerik |
|---|---|
| `/healthz`, `/readyz` | API ayakta mı, veritabanına ulaşıyor mu |
| `/metrics` | Prometheus; kanal ve duruma göre mesajlar, kuyruk gecikmesi, brief sonuçları |
| worker `:8080/metrics`, `/healthz` | Worker başına deneme, yanıt süresi, kaçırılan slot (yalnızca Compose ağında) |
| mock-provider `:8080/stats` | Sağlayıcının gözünden kabul, mükerrer ve en yüksek hız |

```sh
docker compose exec mock-provider wget -qO- http://127.0.0.1:8080/stats
```

## Doğrulama

Çalışan Compose kurulumunda 5.000 kullanıcının tamamına bir kampanya gönderildi (7.459 mesaj). Bu sırada 8 eşzamanlı onay isteği atıldı, bir worker `docker kill` ile öldürüldü ve kuyruktaki 20 mesajın alıcısının izni geri çekildi. Sonuç: 7.439 mesaj kabul edildi, 20'si atlandı, mükerrer 0, en yüksek hız 92 istek/sn, `Retry-After` ihlali 0.

## Sınırlamalar

- **Gerçek Claude API ile denenmedi.** Geliştirme sırasında API anahtarı yoktu. İstemci, Messages API'nin stream biçimini taklit eden bir sunucuya karşı test edildi. `make eval` gerçek modelle çalışmaya hazır, ama gerçek modelin skoru bilinmiyor.
- Mock LLM kural tabanlıdır ve sınırlı Türkçe kalıp tanır. 18 eval senaryosundan 15'ini geçer; "ya da" içeren, İngilizce ve aldatıcı brief'leri yönetemez. Bu skor gerçek modelin doğruluğunu göstermez.
- Kitle kuralı arayüzden doğrudan düzenlenemez; brief değiştirilip yeniden hazırlanır ve bu yeni bir kampanya oluşturur.
- Başlamış gönderim durdurulamaz.
- Kimlik doğrulama, yetkilendirme ve istek başına kota yok. Port yalnızca `127.0.0.1` üzerinden yayınlanır.
- Bir mesaj "bir kampanyada bir kez" kuralına uyar. Aynı içerik iki ayrı kampanyada onaylanırsa iki kez gider; sıklık sınırı yok.
- Mock sağlayıcı kabul ettiği anahtarları bellekte tutar. Gönderim sırasında yeniden başlatılırsa mükerrer koruması sıfırlanır.
- Onay tüm alıcıları belleğe alır. On binlerce kişi için uygun, milyonlarca kişi için parça parça işlenmesi gerekir.
- Seed tarihleri ilk açılışa göredir. Haftalar sonra "son 30 gün" kitleleri küçülür; `make reset` ile yenilenir.
- Arayüz testleri jsdom üzerinde çalışır. Tarayıcı kontrolü geliştirme sırasında elle yapıldı, `make test` içinde değil.
- Bonus maddeler (zamanlama, A/B, dile göre içerik, CI) yapılmadı.
