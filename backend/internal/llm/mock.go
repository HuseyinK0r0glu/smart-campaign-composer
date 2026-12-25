package llm

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"campaign-composer/internal/segment"
)

// Mock is an offline stand-in for Claude. It reads Turkish briefs with a handful
// of patterns, which is enough to demo and test the whole flow without an API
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
		out = mockAnalysis(brief)
	} else {
		out = mockContent(brief)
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
		return "", errors.New("mock llm: istekte brief yok")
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
	Offer    string       `json:"offer"`
	Tone     string       `json:"tone"`
	Notes    []string     `json:"notes"`
}

var (
	windowRe   = regexp.MustCompile(`(?:son )?(\d+) (gun|hafta|ay|yil)`)
	cartRe     = regexp.MustCompile(`sepet\S*( \S+){0,2}? (ekle|birak|unut|terk|at)\S*`)
	buyNegRe   = regexp.MustCompile(`(alisveris\S* yapma[ym]|satin alma[ym]|siparis\S* verme[ym]|alisverisi? tamamlama[ym])\S*`)
	buyPosRe   = regexp.MustCompile(`(alisveris\S* yap(an|mis)|satin al(an|mis)|siparis\S* ver(en|mis))\S*`)
	visitNegRe = regexp.MustCompile(`(ziyaret etme[ym]|siteye girme[ym])\S*`)
	visitPosRe = regexp.MustCompile(`(ziyaret ed(en|ip)|siteye gir(en|ip))\S*`)
	countRe    = regexp.MustCompile(`en az (\d+) (kez|kere|defa|siparis|alisveris)`)
	signupRe   = regexp.MustCompile(`(uye olan|kayit olan|kaydolan)`)
	ageBetween = regexp.MustCompile(`(\d{2})\s?(?:-|ile|ila)\s?(\d{2}) yas`)
	ageMin     = regexp.MustCompile(`(\d{2}) yas\S* (?:ustu|uzeri|ve uzeri|ve ustu|buyuk)`)
	ageMax     = regexp.MustCompile(`(\d{2}) yas\S* (?:alti|ve alti|kucuk)`)
	spendMin   = regexp.MustCompile(`(\d+(?:\.\d{3})*) ?(?:tl|lira)\S*(?: ve)? (?:uzeri|ustu|ustunde|uzerinde|fazla)\S*( \S+){0,2}? harca`)
	percentRe  = regexp.MustCompile(`(?:%\s?|yuzde )(\d{1,2})|(\d{1,2})\s?%`)
	amountRe   = regexp.MustCompile(`(\d+) ?tl (?:indirim|hediye)`)
	everyoneRe = regexp.MustCompile(`herkes|(tum|butun) (kullanici|musteri|uye)`)
	categoryRe = []struct {
		re  *regexp.Regexp
		key string
	}{
		{regexp.MustCompile(`elektronik`), "electronics"}, {regexp.MustCompile(`giyim|moda`), "fashion"},
		{regexp.MustCompile(`kozmetik`), "beauty"}, {regexp.MustCompile(`ev ve yasam|mobilya`), "home"},
		{regexp.MustCompile(`\bspor`), "sports"}, {regexp.MustCompile(`\bkitap`), "books"},
	}
)

func mockAnalysis(brief string) analysis {
	t := segment.Fold(brief)
	var conds []segment.Condition
	add := func(v any) {
		b, _ := json.Marshal(v)
		var c segment.Condition
		if json.Unmarshal(b, &c) == nil {
			conds = append(conds, c)
		}
	}

	var in, out []string
	for _, city := range segment.Cities {
		re := regexp.MustCompile(`\b` + segment.Fold(city) + `(?:['’]\S*|[dt][ae](?:ki|n)?\b|\b)(.{0,16})`)
		if m := re.FindStringSubmatch(t); m != nil {
			if strings.Contains(m[1], "disinda") || strings.Contains(m[1], "haric") {
				out = append(out, city)
			} else {
				in = append(in, city)
			}
		}
	}
	if in != nil {
		add(segment.City{Type: "city", Op: "in", Values: in})
	}
	if out != nil {
		add(segment.City{Type: "city", Op: "not_in", Values: out})
	}
	if strings.Contains(t, "kadin") {
		add(segment.Gender{Type: "gender", Value: "female"})
	} else if strings.Contains(t, "erkek") {
		add(segment.Gender{Type: "gender", Value: "male"})
	}
	if m := ageBetween.FindStringSubmatch(t); m != nil {
		add(segment.Age{Type: "age", Min: num(m[1]), Max: num(m[2])})
	} else if m := ageMin.FindStringSubmatch(t); m != nil {
		add(segment.Age{Type: "age", Min: num(m[1])})
	} else if m := ageMax.FindStringSubmatch(t); m != nil {
		add(segment.Age{Type: "age", Max: num(m[1])})
	}

	var category *string
	for _, c := range categoryRe {
		if c.re.MatchString(t) {
			category = &c.key
			break
		}
	}
	event := func(name string, performed bool, loc []int, cat *string, count int) {
		if loc == nil {
			return
		}
		add(segment.Event{Type: "event", Event: name, Performed: performed,
			WithinDays: windowBefore(t, loc[0]), Category: cat, MinCount: count})
	}
	cart := cartRe.FindStringIndex(t)
	cartDone := cart == nil || !regexp.MustCompile(`eklemeye|atmaya`).MatchString(t[cart[0]:cart[1]])
	buyNeg, buyPos := buyNegRe.FindStringIndex(t), buyPosRe.FindStringIndex(t)
	event("add_to_cart", cartDone, cart, category, 1)
	if cart != nil && buyNeg == nil && regexp.MustCompile(`birak|unut|terk`).MatchString(t[cart[0]:cart[1]]) {
		event("purchase", false, cart, nil, 1) // abandoning a cart implies not buying
	}
	event("purchase", false, buyNeg, nil, 1)
	count := 1
	if m := countRe.FindStringSubmatch(t); m != nil {
		count = *num(m[1])
	}
	event("purchase", true, buyPos, category, count)
	event("visit", false, visitNegRe.FindStringIndex(t), nil, 1)
	event("visit", true, visitPosRe.FindStringIndex(t), nil, 1)
	if m := spendMin.FindStringSubmatch(t); m != nil {
		add(segment.TotalSpend{Type: "total_spend", Min: num(strings.ReplaceAll(m[1], ".", "")),
			WithinDays: windowBefore(t, spendMin.FindStringIndex(t)[0])})
	}
	if loc := signupRe.FindStringIndex(t); loc != nil {
		if d := windowBefore(t, loc[0]); d != nil {
			add(segment.Signup{Type: "signup", MaxDaysAgo: d})
		}
	}
	if conds == nil && everyoneRe.MatchString(t) {
		add(segment.Everyone{Type: "everyone"})
	}

	a := analysis{Decision: "ok", Channels: []string{"sms", "email"}, Offer: mockOffer(t), Tone: "samimi, kısa", Notes: []string{}}
	if strings.Contains(t, "resmi") {
		a.Tone = "resmi"
	}
	hasSMS, hasMail := strings.Contains(t, "sms"), strings.Contains(t, "mail") || strings.Contains(t, "e-posta") || strings.Contains(t, "eposta")
	if hasSMS != hasMail {
		if hasSMS {
			a.Channels = []string{"sms"}
		} else {
			a.Channels = []string{"email"}
		}
	}
	if conds == nil {
		a.Decision = "needs_clarification"
		a.Message = "Kime göndermek istediğini çıkaramadım. Şehir, yaş, alışveriş ya da sepet davranışı gibi bir ölçüt ekler misin? Herkese göndermek istiyorsan \"tüm kullanıcılar\" yaz."
		a.Rule = segment.Rule{AnyOf: []segment.Group{}}
		return a
	}
	a.Rule = segment.Rule{AnyOf: []segment.Group{{AllOf: conds}}}
	return a
}

// windowBefore returns the last time window mentioned before pos, in days.
func windowBefore(t string, pos int) *int {
	var days *int
	for _, m := range windowRe.FindAllStringSubmatchIndex(t, -1) {
		if m[0] > pos {
			break
		}
		n := *num(t[m[2]:m[3]]) * map[string]int{"gun": 1, "hafta": 7, "ay": 30, "yil": 365}[t[m[4]:m[5]]]
		days = &n
	}
	return days
}

func mockOffer(t string) string {
	if m := percentRe.FindStringSubmatch(t); m != nil {
		return "%" + m[1] + m[2] + " indirim"
	}
	if m := amountRe.FindStringSubmatch(t); m != nil {
		return m[1] + " TL indirim"
	}
	return ""
}

type mockDraft struct {
	SMSBody      string `json:"sms_body"`
	EmailSubject string `json:"email_subject"`
	EmailBody    string `json:"email_body"`
}

func mockContent(brief string) mockDraft {
	t := segment.Fold(brief)
	offer := mockOffer(t)
	hook, subject := "sana bir haberimiz var", "Sana özel bir haberimiz var"
	switch {
	case strings.Contains(t, "sepet"):
		hook, subject = "sepetindeki ürünler seni bekliyor", "Sepetin seni bekliyor"
	case buyNegRe.MatchString(t) || visitNegRe.MatchString(t):
		hook, subject = "seni özledik", "Seni özledik"
	case buyPosRe.MatchString(t):
		hook, subject = "bizi tercih ettiğin için teşekkürler", "Teşekkür etmek istedik"
	}
	deal, dealMail := "", "Göz atmak istersen seni bekliyoruz."
	if offer != "" {
		subject += ": " + offer
		deal = " Sana özel " + offer + " seni bekliyor."
		dealMail = "Alışverişini tamamlaman için sana özel " + offer + " tanımladık. Dilediğin zaman kaldığın yerden devam edebilirsin."
	}
	greet := "Merhaba {{first_name}}"
	if strings.Contains(t, "resmi") {
		greet = "Sayın {{first_name}} {{last_name}}"
	}
	return mockDraft{
		SMSBody:      greet + ", " + hook + "." + deal,
		EmailSubject: subject,
		EmailBody:    greet + ",\n\n" + strings.ToUpper(hook[:1]) + hook[1:] + ".\n\n" + dealMail + "\n\nSevgiler",
	}
}

func num(s string) *int {
	n, _ := strconv.Atoi(s)
	return &n
}
