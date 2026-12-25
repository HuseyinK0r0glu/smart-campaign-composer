# Kararlar

Her başlıkta karar, neden ve elenen seçenek var.

## Genel mimari

**React.** Case dokümanı Vue.js, onu gönderen mail ise "frontend seçimi sana ait" diyor. Mail esas alındı.

**Tek veritabanı: kuyruk ve hız sınırı da Postgres'te.** Onay, alıcı listesini dondurup mesajları kuyruğa aynı transaction'da yazıyor. Redis ya da RabbitMQ kullansaydım "kampanya onaylandı ama kuyruğa yazılamadı" durumu için ayrıca outbox gerekecekti. Kanal başına 100 mesaj/sn Postgres için küçük bir yük. Bedeli: binlerce mesaj/sn gerektiğinde bu tasarım yetmez, o noktada kuyruğu ayırmak gerekir.

**API ve worker ayrı süreçler, tek kod tabanı.** Worker sayısı API'den bağımsız artıyor. Compose iki worker ile açılıyor ki eşzamanlılık iddiası varsayılan kurulumda sınansın.

## AI

**Model SQL değil, kapalı bir kural dili üretiyor.** `any_of / all_of` biçiminde, 7 koşul tipli JSON. Bilinmeyen alan, tip, şehir veya aralık dışı sayı reddediliyor. SQL'i yalnızca backend kuruyor ve değerler bind parametresi. Elenen: üretilen SQL'i salt okunur rolde çalıştırmak. Enjeksiyonu sınırlardı ama kuralı kullanıcıya açıklamayı ve doğrulamayı zorlaştırırdı.

**Derinliği sabit VE/VEYA.** Özyinelemeli ağaç yerine "VE gruplarının VEYA'sı" kullandım. Aynı ifadeleri kapsıyor, şeması ve ekrandaki anlatımı basit kalıyor.

**Boş kural "herkes" demek değil.** Herkese göndermek için modelin açıkça `everyone` yazması gerekiyor. Eksik çıktı yanlışlıkla toplu gönderime dönüşmüyor.

**Structured output kullansam da her şeyi yeniden doğruluyorum.** Şema biçimi sağlıyor ama şehir adı veya sayı aralığı gibi kuralları ifade etmiyor. Doğrulama düşerse hata modele bir kez geri veriliyor. İkincide de olmazsa kitle için işlem duruyor, metin için taslak sorunlarıyla birlikte pazarlamacıya gösteriliyor.

**İki ayrı çağrı.** Önce kitle, sonra metin. Metin çağrısı kitledeki en uzun ismi bilerek doğrulanabiliyor ve kullanıcı kitleyi metni beklemeden görüyor.

**Prompt injection: modele güvenmek yerine etkisini sınırlamak.**
1. Brief, JSON olarak kaçışlanıp etiket içine konuyor; etiketi kapatamıyor.
2. Modelin aracı yok ve çıktısı kapalı kural dili. Kandırılsa bile yapabileceği en kötü şey yanlış kitle veya metin önermek.
3. İzin filtresi, limitler ve onay modelin dışında.
4. Brief'te olmayan bağlantı onayı engelliyor (backend'de de). Brief'te olmayan sayı uyarı olarak görünüyor.
5. Son karar insanda; kural düz Türkçe gösteriliyor.

**Doğruluğu kuralın metniyle değil, seçtiği kişilerle ölçüyorum.** Eval, beklenen ve üretilen kuralı aynı veritabanında çalıştırıp precision ve recall hesaplıyor. Aynı kitleyi farklı yazan iki kural eşit sayılıyor. 18 senaryoda belirsiz, aldatıcı ve injection içeren brief'ler de var.

**Mock LLM aynı arayüzün arkasında ham JSON üretiyor.** Ayrıştırma, doğrulama ve stream kodu iki modda da aynı. Claude hata verince mock'a düşülmüyor, çünkü kullanıcı metnin gerçek modelden gelmediğini fark etmezdi.

**Varsayılan model `claude-opus-5-6`, düşük effort.** Kısa ve yapılandırılmış iş. `ANTHROPIC_MODEL` ile değişiyor. API'nin sunucu taraflı `fallbacks` özelliği açık: güvenlik sınıflandırıcısı isteği reddederse başka bir model yanıtlıyor.

## İçerik

**160 karakter sınırı kişiselleştirmeden sonra uygulanıyor.** `{{first_name}}` 14 karakter, "Abdurrahman" 11. Kontrol, kitledeki en uzun değerle yapılıyor ve onay anında gerçek alıcılarla tekrarlanıyor. İsmi olmayanlara "değerli müşterimiz" yazılıyor ve o da hesaba katılıyor.

**Türkçe karakter uyarısı.** ş, ğ, ı gibi harfler SMS'i UCS-2'ye geçirir ve parça 70 karaktere iner. Case sınırı 160 karakter olduğu için bunu engellemiyorum, parça sayısını gösteriyorum.

## Onay

**Onay, görülen sürümü onaylar.** İstek sürüm numarası taşıyor; içerik arada değiştiyse 409 dönüyor. Satır kilidi eşzamanlı onayları sıraya sokuyor, aynı sürümün ikinci onayı başarı dönüp hiçbir şey eklemiyor. `UNIQUE (campaign_id, user_id, channel)` son emniyet.

**Kitle onay anında hesaplanıp donduruluyor.** Ekrandaki sayı ile gönderilen sayı arada yeni bir alışveriş olursa birkaç kişi oynayabilir. Güncel olanı tercih ettim.

## Gönderim

**Garanti: en az bir kez istek, en fazla bir kez teslim.** Ağ üzerinden tam bir kez göndermek mümkün değil. Mesaj kimliği idempotency anahtarı ve her denemede aynı. Sağlayıcı kabul edip yanıt veremeden bağlantı koparsa mesaj "belirsiz" işaretlenip aynı anahtarla tekrar soruluyor. Denemeler biterse sağlayıcıya durum sorgusu yapılıyor. O da yanıtsızsa sonuç "Gönderilemedi" değil "Belirsiz", çünkü yanlış bir "gönderilemedi" elle ikinci gönderime yol açar. Bu garanti sağlayıcının idempotency anahtarını desteklemesine bağlı.

**Süreli sahiplik (lease).** Worker mesajı `SKIP LOCKED` ile 30 saniyeliğine alıyor. Ölürse mesaj başka worker'a geçiyor. Geç uyanan eski worker, sahipliği kaybettiği için ne gönderebiliyor ne de durumu değiştirebiliyor.

**Saniyede 90 slot, 100 değil.** Slotlar veritabanı saatine göre dağıtılıyor ve en fazla 100 ms geç kullanılabiliyor. Böylece herhangi bir 1 saniyelik pencerede en çok 1,1 × 90 + 1 = 100 istek çıkabiliyor. 100 slot dağıtsaydım tek bir gecikme sınırı aşardı. Bedeli yaklaşık %10 kapasite.

**429 bütün kanalı durduruyor.** Sıradaki mesaj da aynı yanıtı alacağı için bekleme ortak tabloya yazılıyor. `Retry-After` saniye veya HTTP tarihi olabilir; tarih, saat farkına karşı yanıttaki `Date` ile karşılaştırılıyor. 429 mesajın deneme hakkından düşmüyor. Diğer hatalarda jitter'lı üstel bekleme ve en çok 5 deneme var; 429 dışındaki 4xx tekrar denenmiyor.

**İzin üç yerde uygulanıyor.** Onayda alıcı seçilirken, izin geri çekildiğinde kuyruktaki mesajlar aynı transaction'da düşürülerek ve her istekten hemen önce. Geriye yalnızca son kontrol ile isteğin çıkması arasındaki milisaniyeler kalıyor. İzin tekrar verilirse düşen mesaj geri gelmiyor.

**Go'nun gizli tekrarı kapatıldı.** `net/http`, `Idempotency-Key` taşıyan isteği bağlantı kopunca kendiliğinden yineliyor. Bu hem hız sınırını hem deneme kaydını atlıyordu. Testi: `TestBrokenConnectionIsOneRequest`.

## Arayüz

**Stream için SSE.** Veri tek yönlü; WebSocket gereksizdi. Metin üretimi tarayıcı kapansa da sunucuda tamamlanıyor, sayfa yenilenince sonuç bulunuyor.

**Canlı durum veritabanından okunuyor.** Yarım saniyede bir tam görüntü gönderiliyor. Hangi worker'ın gönderdiğinden bağımsız doğru ve yeniden bağlanan istemcinin geçmişe ihtiyacı yok. Bedeli: her açık sekme bir sorgu döngüsü demek.

**Onay modal yerine aynı çubukta iki adım.** İkinci adım mesaj sayısını ve geri dönüşü olmadığını söylüyor.
