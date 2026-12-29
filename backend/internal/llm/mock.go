package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"campaign-composer/internal/content"
	"campaign-composer/internal/i18n"
	"campaign-composer/internal/segment"
)

// Mock is an offline stand-in for Claude. It reads English and Turkish briefs with
// a handful of patterns, which is enough to demo and test the whole flow without an API
// key. It understands far less than the real model and is no evidence of the
// real model's quality.
type Mock struct {
	// ChunkDelay is the pause between streamed chunks, to look like a real stream.
	ChunkDelay time.Duration
}

func (Mock) Name() string { return "mock" }

func (m Mock) Generate(ctx context.Context, req Request, onText func(string)) (string, error) {
	brief, err := extractBrief(req.User)
	if err != nil {
		return "", err
	}
	var out any
	if req.Task == TaskSegment {
		out = mockAnalysis(brief, req.Lang)
	} else {
		out = mockTexts(brief, req.Texts)
	}
	b, err := json.Marshal(out)
	if err != nil {
		return "", err
	}
	runes := []rune(string(b))
	for i := 0; i < len(runes); i += 4 {
		if m.ChunkDelay > 0 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(m.ChunkDelay):
			}
		}
		if onText != nil {
			onText(string(runes[i:min(i+4, len(runes))]))
		}
	}
	return string(b), nil
}

var briefRe = regexp.MustCompile(`(?s)<brief>\s*(".*?")\s*</brief>`)

func extractBrief(user string) (string, error) {
	m := briefRe.FindStringSubmatch(user)
	if m == nil {
		return "", errors.New("mock llm: no brief in the request")
	}
	var s string
	err := json.Unmarshal([]byte(m[1]), &s)
	return s, err
}

type analysis struct {
	Decision string       `json:"decision"`
	Message  string       `json:"message"`
	Rule     segment.Rule `json:"rule"`
	Channels []string     `json:"channels"`
	Language string       `json:"language"`
	Offer    string       `json:"offer"`
	Tone     string       `json:"tone"`
	Notes    []string     `json:"notes"`
}

var (
	englishRe   = regexp.MustCompile(`\b(?:the|to|who|in|and|send|users|customers|our|of|with|for|have|their|about)\b`)
	turkishRe   = regexp.MustCompile(`\b(?:ve|ile|icin|son|olan|bir|gonder|(?:kullanici|musteri|indirim|kampanya|mesaj|haber|gun|alisveris|sepet|yapma|yapan|duyur)\w*)\b`)
	turkishABC  = regexp.MustCompile(`[ğşıİçöüĞŞÇÖÜ]`)
	toEnglishRe = regexp.MustCompile(`\bin english\b|\bingilizce\b`)
	toTurkishRe = regexp.MustCompile(`\bin turkish\b|\bturkce\b`)

	percentRe = regexp.MustCompile(`(?:%\s?|yuzde )(\d{1,2})|\b(\d{1,2})\s?(?:%|percent)`)
	amountRe  = regexp.MustCompile(`\b(\d+) ?tl (?:gift|voucher|discount|off|indirim|hediye)`)
	smsRe     = regexp.MustCompile(`\bsms\b|\btext message`)
	emailRe   = regexp.MustCompile(`\be-?mail|\be-?posta`)
	formalRe  = regexp.MustCompile(`\bformal|\bresmi`)
)

// briefLanguage guesses the language of a brief from its common words.
func briefLanguage(brief string) string {
	t := segment.Fold(brief)
	en, tr := len(englishRe.FindAllString(t, -1)), len(turkishRe.FindAllString(t, -1))
	if tr > en || tr == en && turkishABC.MatchString(brief) {
		return i18n.TR
	}
	return i18n.EN
}

// copyLanguage is the brief's own language unless it asks for the other one.
func copyLanguage(brief string) string {
	t := segment.Fold(brief)
	switch {
	case toEnglishRe.MatchString(t):
		return i18n.EN
	case toTurkishRe.MatchString(t):
		return i18n.TR
	default:
		return briefLanguage(brief)
	}
}

func appendCondition(conds []segment.Condition, v any) []segment.Condition {
	b, _ := json.Marshal(v)
	var c segment.Condition
	if json.Unmarshal(b, &c) != nil {
		return conds
	}
	return append(conds, c)
}

func mockAnalysis(brief, lang string) analysis {
	t := segment.Fold(brief)
	conditions := conditionsEN
	if briefLanguage(brief) == i18n.TR {
		conditions = conditionsTR
	}
	conds, language := conditions(t), copyLanguage(brief)
	a := analysis{Decision: "ok", Channels: []string{"sms", "email"}, Language: language,
		Offer: mockOffer(t, language), Tone: "friendly and short", Notes: []string{}}
	if formalRe.MatchString(t) {
		a.Tone = "formal"
	}
	if hasSMS, hasMail := smsRe.MatchString(t), emailRe.MatchString(t); hasSMS != hasMail {
		if hasSMS {
			a.Channels = []string{"sms"}
		} else {
			a.Channels = []string{"email"}
		}
	}
	if conds == nil {
		a.Decision = "needs_clarification"
		a.Message = "I could not tell who this should go to. Can you add a criterion such as city, age, purchases or cart activity? To send to everyone, write \"all users\"."
		if lang == i18n.TR {
			a.Message = "Kime göndermek istediğini çıkaramadım. Şehir, yaş, alışveriş ya da sepet davranışı gibi bir ölçüt ekler misin? Herkese göndermek istiyorsan \"tüm kullanıcılar\" yaz."
		}
		a.Rule = segment.Rule{AnyOf: []segment.Group{}}
		return a
	}
	a.Rule = segment.Rule{AnyOf: []segment.Group{{AllOf: conds}}}
	return a
}

func mockOffer(t, lang string) string {
	percent, amount := "%s%% off", "%s TL off"
	if lang == i18n.TR {
		percent, amount = "%%%s indirim", "%s TL indirim"
	}
	if m := percentRe.FindStringSubmatch(t); m != nil {
		return fmt.Sprintf(percent, m[1]+m[2])
	}
	if m := amountRe.FindStringSubmatch(t); m != nil {
		return fmt.Sprintf(amount, m[1])
	}
	return ""
}

// mockCopy is the fixed wording of the mock in one language.
type mockCopy struct {
	news, cart, lapsed, buyer       [2]string // sentence in the text, email subject
	greeting, formal                string
	smsOffer, mailOffer, mailNoDeal string
	closing                         string
}

var mockCopies = map[string]mockCopy{
	i18n.EN: {
		news:     [2]string{"we have some news for you", "We have some news for you"},
		cart:     [2]string{"the items in your cart are waiting for you", "Your cart is waiting for you"},
		lapsed:   [2]string{"we miss you", "We miss you"},
		buyer:    [2]string{"thank you for choosing us", "Thank you for choosing us"},
		greeting: "Hi {{first_name}}", formal: "Dear {{first_name}} {{last_name}}",
		smsOffer:   " Just for you: %s.",
		mailOffer:  "We have an offer just for you: %s. Come back whenever you are ready.",
		mailNoDeal: "Come and have a look whenever you like.", closing: "Best wishes",
	},
	i18n.TR: {
		news:     [2]string{"sana bir haberimiz var", "Sana özel bir haberimiz var"},
		cart:     [2]string{"sepetindeki ürünler seni bekliyor", "Sepetin seni bekliyor"},
		lapsed:   [2]string{"seni özledik", "Seni özledik"},
		buyer:    [2]string{"bizi tercih ettiğin için teşekkürler", "Teşekkür etmek istedik"},
		greeting: "Merhaba {{first_name}}", formal: "Sayın {{first_name}} {{last_name}}",
		smsOffer:   " Sana özel %s tanımladık.",
		mailOffer:  "Alışverişini tamamlaman için sana özel %s tanımladık. Dilediğin zaman kaldığın yerden devam edebilirsin.",
		mailNoDeal: "Göz atmak istersen seni bekliyoruz.", closing: "Sevgiler",
	},
}

// mockTexts writes every text asked for. Several are told apart by a prefix.
func mockTexts(brief string, keys []content.Key) any {
	if len(keys) == 1 {
		return mockContent(brief, keys[0])
	}
	out := map[string]string{}
	for _, k := range keys {
		d := mockContent(brief, k)
		out[k.Prefix()+"sms_body"], out[k.Prefix()+"email_subject"], out[k.Prefix()+"email_body"] = d.SMSBody, d.EmailSubject, d.EmailBody
	}
	return out
}

func mockContent(brief string, key content.Key) content.Draft {
	t, lang := segment.Fold(brief), key.Language
	c, offer := mockCopies[lang], mockOffer(t, lang)
	any := func(res ...*regexp.Regexp) bool {
		return slices.ContainsFunc(res, func(re *regexp.Regexp) bool { return re.MatchString(t) })
	}
	hook := c.news
	switch {
	case any(cartReEN, cartReTR):
		hook = c.cart
	case any(buyNegReEN, visitNegReEN, buyNegReTR, visitNegReTR):
		hook = c.lapsed
	case any(buyPosReEN, spendMinEN, buyPosReTR, spendMinTR):
		hook = c.buyer
	}
	subject, deal, dealMail := hook[1], "", c.mailNoDeal
	if offer != "" {
		subject += ": " + offer
		deal, dealMail = fmt.Sprintf(c.smsOffer, offer), fmt.Sprintf(c.mailOffer, offer)
	}
	greet := c.greeting
	if formalRe.MatchString(t) {
		greet = c.formal
	}
	sentence := strings.ToUpper(hook[0][:1]) + hook[0][1:] + "."
	if key.Variant == content.Variants[1] { // side B leads with the offer
		lead, title := c.mailNoDeal, "{{first_name}}, "+hook[0]
		if offer != "" {
			lead, title = strings.TrimSpace(deal), offer+": "+hook[1]
		}
		return content.Draft{
			SMSBody:      greet + "! " + lead + " " + sentence,
			EmailSubject: title,
			EmailBody:    greet + ",\n\n" + dealMail + "\n\n" + sentence + "\n\n" + c.closing,
		}
	}
	return content.Draft{
		SMSBody:      greet + ", " + hook[0] + "." + deal,
		EmailSubject: subject,
		EmailBody:    greet + ",\n\n" + sentence + "\n\n" + dealMail + "\n\n" + c.closing,
	}
}

func num(s string) *int {
	n, _ := strconv.Atoi(s)
	return &n
}
