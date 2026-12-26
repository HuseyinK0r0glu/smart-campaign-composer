package llm

import (
	"strings"
	"testing"

	"campaign-composer/internal/i18n"
)

func TestMockReadsBriefs(t *testing.T) {
	for brief, want := range map[string]string{
		"Son 30 günde sepetini terk eden İzmir'deki kadınlar":           "lives in Izmir | female | added to cart in the last 30 days | did not make a purchase in the last 30 days",
		"Users who added to cart in the last 30 days but did not buy":   "added to cart in the last 30 days | did not make a purchase in the last 30 days",
		"Users who added to cart but didn't buy in the last 7 days":     "added to cart in the last 7 days | did not make a purchase in the last 7 days",
		"Users who in the last month visited the site and never bought": "never made a purchase | visited the site in the last 30 days",
		"Women over 40 outside Istanbul and Ankara":                     "does not live in Ankara, Istanbul | female | aged at least 41",
		"Send a discount to women who bought books":                     "female | made a purchase in books",
		"People under 30 who bought books":                              "aged at most 29 | made a purchase in books",
		"Customers who have not visited the site for 60 days":           "did not visit the site in the last 60 days",
		"Customers who left items in their basket in the past 3 days":   "added to cart in the last 3 days | did not make a purchase in the last 3 days",
	} {
		a := mockAnalysis(brief, i18n.EN)
		if a.Decision != "ok" {
			t.Errorf("%s: %s", brief, a.Decision)
			continue
		}
		if got := strings.Join(a.Rule.Describe(i18n.EN)[0], " | "); got != want {
			t.Errorf("%s\n got  %s\n want %s", brief, got, want)
		}
	}
}

func TestMockLanguages(t *testing.T) {
	for brief, want := range map[string]string{
		"Send a message to users in Muğla":             i18n.EN,
		"Muğla'daki kullanıcılara mesaj gönder":        i18n.TR,
		"Istanbuldaki kullanicilara haber ver":         i18n.TR, // no Turkish letters
		"Ankara'daki müşterilere duyur, İngilizce yaz": i18n.EN,
		"Tell users in Ankara the news, in Turkish":    i18n.TR,
	} {
		if got := copyLanguage(brief); got != want {
			t.Errorf("%s: %s", brief, got)
		}
	}
	// The question is in the marketer's language, whatever the brief is in.
	if m := mockAnalysis("Prepare a nice campaign for us", i18n.TR).Message; !strings.Contains(m, "Kime göndermek") {
		t.Error(m)
	}
}
