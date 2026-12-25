# AI oturum kayıtları

- Araç: Claude Code. Kod, testler ve dokümanlar bu oturumlarda üretildi.
- Her `.jsonl` dosyası bir oturumun ham kaydıdır. `python3 scripts/export_sessions.py` ile kopyalanır; konuşma kısaltılmaz veya yeniden yazılmaz.
- Maskelenenler: API anahtarları, token'lar, e-posta adresleri, üçüncü kişi adları ve bu işle ilgisi olmayan proje adları. Yerlerinde `[EMAIL]`, `[OTHER_PROJECT]`, `[MASKED]` gibi etiketler görünür.
- Bir oturum kendi kaydını commit ettiği için dosyanın sonu, o commit'ten hemen önceki ana kadardır.
- Claude Code uzaktan bağlantı için aynı oturumun ikinci bir kopyasını tutuyor (aynı kayıt kimlikleri). Tekrar olduğu için eklenmedi.
