package i18n

var turkish = map[string]string{
	// campaign
	"campaign not found": "kampanya bulunamadı",
	"the campaign changed while you were viewing it, refresh the page and check the latest version": "kampanya sen bakarken değişti, sayfayı yenileyip son halini kontrol et",
	"the campaign is not in the right state for this action":                                        "kampanya bu işlem için uygun durumda değil",
	"nobody in this audience has consented to the selected channels":                                "bu kitlede seçili kanallardan izin veren kimse yok",
	"sending has already started, it can no longer be cancelled":                                    "gönderim başladı, artık iptal edilemez",
	"choose a sending time in the future":                                                           "gelecekte bir gönderim zamanı seç",
	"the sending time can be at most a year away":                                                   "gönderim zamanı en fazla bir yıl sonrası olabilir",
	"every version of the copy has to be sent back":                                                 "metnin bütün sürümleri geri gönderilmeli",
	"the content is not ready for approval":                                                         "içerik onaya hazır değil",

	// composer and llm
	"the AI could not produce a valid result, make the brief a little clearer and try again": "AI geçerli bir sonuç üretemedi, brief'i biraz daha açık yazıp tekrar dene",
	"the brief must be between %d and %d characters":                                         "brief %d ile %d karakter arasında olmalı",
	"could not reach Claude, try again":                                                      "Claude'a ulaşılamadı, tekrar dene",
	"the Claude API key is invalid or not authorized, check ANTHROPIC_API_KEY":               "Claude API anahtarı geçersiz veya yetkisiz, ANTHROPIC_API_KEY değerini kontrol et",
	"Claude is busy right now, try again in a moment":                                        "Claude şu an yoğun, biraz sonra tekrar dene",
	"the Claude request failed (HTTP %d)":                                                    "Claude isteği başarısız oldu (HTTP %d)",

	// content
	"SMS text":            "SMS metni",
	"Email subject":       "E-posta konusu",
	"Email body":          "E-posta metni",
	"%s cannot be empty.": "%s boş olamaz.",
	"{{%s}} is not recognised. Available: {{first_name}}, {{last_name}}, {{city}}.":                                   "{{%s}} tanınmıyor. Kullanılabilenler: {{first_name}}, {{last_name}}, {{city}}.",
	"A personalization bracket is not closed.":                                                                        "Kapanmamış bir kişiselleştirme parantezi var.",
	"Contains an invisible control character.":                                                                        "Görünmeyen kontrol karakteri içeriyor.",
	"Comes to %d characters with the longest name; the limit is %d.":                                                  "En uzun isimle %d karakter oluyor; sınır %d.",
	"The email subject must be a single line.":                                                                        "E-posta konusu tek satır olmalı.",
	"Contains a link that is not in the brief: %s":                                                                    "Brief'te olmayan bir bağlantı içeriyor: %s",
	"the audience changed while you were viewing it: now %d SMS and %d e-mail recipients. Check it and approve again": "sen bakarken hedef kitle değişti: şimdi %d SMS ve %d e-posta alıcısı var. Kontrol edip yeniden onayla",
	"Say how many recipients you saw for each channel.":                                                               "Her kanal için gördüğün alıcı sayısını belirt.",
	"Contains a percentage that is not in the brief: %s%%. Check that it is correct.":                                 "Brief'te geçmeyen bir yüzde içeriyor: %%%s. Doğruluğunu kontrol et.",
	"Contains a number that is not in the brief: %s. Check that it is correct.":                                       "Brief'te geçmeyen bir sayı içeriyor: %s. Doğruluğunu kontrol et.",

	"Variants A and B are the same here, so the test compares nothing.": "A ve B varyantları burada aynı, bu yüzden test bir şey karşılaştırmıyor.",

	// httpapi
	"The AI declined to answer this request. Change the brief and try again.":                        "AI bu isteği yanıtlamayı reddetti. Brief'i değiştirip tekrar dene.",
	"The campaign could not be prepared, try again.":                                                 "Kampanya hazırlanamadı, tekrar dene.",
	"Preparation was interrupted, try again.":                                                        "Hazırlık yarıda kaldı, tekrar dene.",
	"No users match these criteria. Try a longer time window or remove a criterion.":                 "Bu ölçütlere uyan kullanıcı yok. Süreyi uzatmayı ya da bir ölçütü çıkarmayı dene.",
	"Matching users: %d, but none of them has consented to be contacted. Try widening the audience.": "Bu ölçütlere uyan %d kullanıcının hiçbiri iletişim izni vermemiş. Kitleyi genişletmeyi dene.",
	"language_mode must be single or recipient.":                                                     "language_mode, single ya da recipient olmalı.",
	"Select at least one channel.":                                                                   "En az bir kanal seçili olmalı.",
	"A parameter in the address is not valid.":                                                       "Adresteki bir parametre geçerli değil.",
	"User not found.": "Kullanıcı bulunamadı.",
	"channel (sms, email) and granted (true, false) are required.": "channel (sms, email) ve granted (true, false) gerekli.",
	"The database is unreachable.":                                 "Veritabanına ulaşılamıyor.",
	"Content-Type must be application/json.":                       "Content-Type application/json olmalı.",
	"The request body could not be read.":                          "İstek gövdesi okunamadı.",
	"Not found.":                                                   "Kayıt bulunamadı.",
	"Something went wrong, try again.":                             "Beklenmeyen bir hata oluştu, tekrar dene.",
}
