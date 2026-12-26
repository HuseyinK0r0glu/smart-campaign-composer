package segment

import "strings"

// Cities lists the 81 provinces of Türkiye in their canonical spelling:
// the official one, except for the two with an established English form.
var Cities = []string{
	"Adana", "Adıyaman", "Afyonkarahisar", "Ağrı", "Aksaray", "Amasya", "Ankara", "Antalya", "Ardahan", "Artvin",
	"Aydın", "Balıkesir", "Bartın", "Batman", "Bayburt", "Bilecik", "Bingöl", "Bitlis", "Bolu", "Burdur",
	"Bursa", "Çanakkale", "Çankırı", "Çorum", "Denizli", "Diyarbakır", "Düzce", "Edirne", "Elazığ", "Erzincan",
	"Erzurum", "Eskişehir", "Gaziantep", "Giresun", "Gümüşhane", "Hakkari", "Hatay", "Iğdır", "Isparta", "Istanbul",
	"Izmir", "Kahramanmaraş", "Karabük", "Karaman", "Kars", "Kastamonu", "Kayseri", "Kırıkkale", "Kırklareli", "Kırşehir",
	"Kilis", "Kocaeli", "Konya", "Kütahya", "Malatya", "Manisa", "Mardin", "Mersin", "Muğla", "Muş",
	"Nevşehir", "Niğde", "Ordu", "Osmaniye", "Rize", "Sakarya", "Samsun", "Siirt", "Sinop", "Sivas",
	"Şanlıurfa", "Şırnak", "Tekirdağ", "Tokat", "Trabzon", "Tunceli", "Uşak", "Van", "Yalova", "Yozgat", "Zonguldak",
}

var folder = strings.NewReplacer(
	"İ", "i", "I", "i", "ı", "i", "Ş", "s", "ş", "s", "Ğ", "g", "ğ", "g",
	"Ü", "u", "ü", "u", "Ö", "o", "ö", "o", "Ç", "c", "ç", "c", "\u0307", "",
)

// Fold lowercases and strips Turkish diacritics, so "ISTANBUL", "istanbul" and
// "İstanbul" compare equal. strings.ToLower alone gets İ/I/ı wrong.
func Fold(s string) string { return strings.ToLower(folder.Replace(strings.TrimSpace(s))) }

var cityIndex = func() map[string]string {
	m := make(map[string]string, len(Cities))
	for _, c := range Cities {
		m[Fold(c)] = c
	}
	return m
}()

// CanonicalCity resolves any common spelling to the canonical province name.
func CanonicalCity(s string) (string, bool) {
	c, ok := cityIndex[Fold(s)]
	return c, ok
}
