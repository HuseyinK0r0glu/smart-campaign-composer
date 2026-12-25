# Campaign Composer

Brief'i kitle kuralına ve SMS/e-posta metnine çeviren, onaydan sonra gönderen uygulama. Go backend, Postgres, React arayüz.

## Komutlar

Yalnızca Docker gerekir.

- `make up`: uygulama, http://localhost:8088
- `make test`: tüm testler (`make test-backend` ve `make test-web` ayrı ayrı da çalışır)
- `make eval`: AI doğruluk ölçümü; `ANTHROPIC_API_KEY` varsa gerçek Claude'u çağırır ve ücretlidir
- `make reset`: veritabanını siler; sonraki açılışta yeniden seed edilir

Yerel araçlarla hızlı döngü: `cd backend && go test ./...` (`TEST_DATABASE_URL` yoksa veritabanı testleri atlanır), `cd web && npm run check`, `cd web && npm run dev` (çalışan `make up` API'sini kullanır).

## Yapı

- `backend/cmd/`: `api`, `worker`, `mockprovider`, `eval`
- `backend/internal/segment`: kural dili; doğrulama, SQL, Türkçe açıklama
- `backend/internal/content`: kişiselleştirme, kanal limitleri, brief'e sadakat
- `backend/internal/llm`: `Client` arayüzü; `Claude` ve `Mock`
- `backend/internal/composer`: prompt'lar, model çıktısının ayrıştırılması, onarım
- `backend/internal/campaign`: kampanya kaydı, kitle sorgusu, onay, izin
- `backend/internal/delivery`: kuyruk, hız sınırı, retry, worker
- `backend/internal/httpapi`: HTTP, SSE, metrikler
- `backend/internal/eval`: senaryolar (`cases.json`) ve puanlama
- `web/src`: arayüz; API tipleri `api.ts`, görsel kurallar `DESIGN.md`

## Bozulmaması gereken kurallar

- Model çıktısı güvenilmez. SQL yalnızca `segment.Rule.Compile` üretir ve her değer bind parametresidir.
- İzin filtresi modele bırakılmaz: `Approve` alıcı seçerken, `Queue.Begin` her istekten hemen önce uygular.
- Sağlayıcıya giden her istek sırasıyla `Limiter.Reserve`, `Queue.Begin`, `Slot.Expired` adımlarından geçer.
- `messages.id` sağlayıcıya giden idempotency anahtarıdır; tekrar denemede değişmez.
- `Provider.Send` içindeki `req.GetBody = nil` kaldırılmaz. Kaldırılırsa Go, kopan isteği hız sınırını atlayarak kendisi yineler.
- Worker'ın mesaj güncellemeleri `lease` koşulu taşır.
- Claude hata verirse mock'a düşülmez; hata gösterilir.

## Değişiklik yaparken

- Yeni koşul tipi: `segment/conditions.go`, `Condition.UnmarshalJSON`, `segment/schema.go`, `composer/prompts.go` ve `eval/cases.json` birlikte değişir.
- Metin kuralları `content/content.go` ile `web/src/text.ts` içinde aynı olmalı; backend'inki belirleyicidir.
- Şema değişikliği yeni bir `db/migrations/NNN_*.sql` dosyasıdır; uygulanmış dosya değiştirilmez.
- Kullanıcıya görünen metinler Türkçe, kod ve yorumlar İngilizce.
