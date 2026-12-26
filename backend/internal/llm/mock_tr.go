package llm

import (
	"regexp"
	"strings"

	"campaign-composer/internal/segment"
)

var (
	windowReTR   = regexp.MustCompile(`(?:son )?(\d+) (gun|hafta|ay|yil)`)
	cartReTR     = regexp.MustCompile(`sepet\S*( \S+){0,2}? (ekle|birak|unut|terk|at)\S*`)
	buyNegReTR   = regexp.MustCompile(`(alisveris\S* yapma[ym]|satin alma[ym]|siparis\S* verme[ym]|alisverisi? tamamlama[ym])\S*`)
	buyPosReTR   = regexp.MustCompile(`(alisveris\S* yap(an|mis)|satin al(an|mis)|siparis\S* ver(en|mis))\S*`)
	visitNegReTR = regexp.MustCompile(`(ziyaret etme[ym]|siteye girme[ym])\S*`)
	visitPosReTR = regexp.MustCompile(`(ziyaret ed(en|ip)|siteye gir(en|ip))\S*`)
	countReTR    = regexp.MustCompile(`en az (\d+) (kez|kere|defa|siparis|alisveris)`)
	signupReTR   = regexp.MustCompile(`(uye olan|kayit olan|kaydolan)`)
	ageBetweenTR = regexp.MustCompile(`(\d{2})\s?(?:-|ile|ila)\s?(\d{2}) yas`)
	ageMinTR     = regexp.MustCompile(`(\d{2}) yas\S* (?:ustu|uzeri|ve uzeri|ve ustu|buyuk)`)
	ageMaxTR     = regexp.MustCompile(`(\d{2}) yas\S* (?:alti|ve alti|kucuk)`)
	spendMinTR   = regexp.MustCompile(`(\d+(?:\.\d{3})*) ?(?:tl|lira)\S*(?: ve)? (?:uzeri|ustu|ustunde|uzerinde|fazla)\S*( \S+){0,2}? harca`)
	everyoneReTR = regexp.MustCompile(`herkes|(tum|butun) (kullanici|musteri|uye)`)
	categoryReTR = []struct {
		re  *regexp.Regexp
		key string
	}{
		{regexp.MustCompile(`elektronik`), "electronics"}, {regexp.MustCompile(`giyim|moda`), "fashion"},
		{regexp.MustCompile(`kozmetik`), "beauty"}, {regexp.MustCompile(`ev ve yasam|mobilya`), "home"},
		{regexp.MustCompile(`\bspor`), "sports"}, {regexp.MustCompile(`\bkitap`), "books"},
	}
)

// conditionsTR reads the audience of a brief in Turkish. t is folded.
func conditionsTR(t string) []segment.Condition {
	var conds []segment.Condition
	add := func(v any) { conds = appendCondition(conds, v) }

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
	if m := ageBetweenTR.FindStringSubmatch(t); m != nil {
		add(segment.Age{Type: "age", Min: num(m[1]), Max: num(m[2])})
	} else if m := ageMinTR.FindStringSubmatch(t); m != nil {
		add(segment.Age{Type: "age", Min: num(m[1])})
	} else if m := ageMaxTR.FindStringSubmatch(t); m != nil {
		add(segment.Age{Type: "age", Max: num(m[1])})
	}

	var category *string
	for _, c := range categoryReTR {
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
			WithinDays: windowBeforeTR(t, loc[0]), Category: cat, MinCount: count})
	}
	cart := cartReTR.FindStringIndex(t)
	cartDone := cart == nil || !regexp.MustCompile(`eklemeye|atmaya`).MatchString(t[cart[0]:cart[1]])
	buyNeg, buyPos := buyNegReTR.FindStringIndex(t), buyPosReTR.FindStringIndex(t)
	event("add_to_cart", cartDone, cart, category, 1)
	if cart != nil && buyNeg == nil && regexp.MustCompile(`birak|unut|terk`).MatchString(t[cart[0]:cart[1]]) {
		event("purchase", false, cart, nil, 1) // abandoning a cart implies not buying
	}
	event("purchase", false, buyNeg, nil, 1)
	count := 1
	if m := countReTR.FindStringSubmatch(t); m != nil {
		count = *num(m[1])
	}
	event("purchase", true, buyPos, category, count)
	event("visit", false, visitNegReTR.FindStringIndex(t), nil, 1)
	event("visit", true, visitPosReTR.FindStringIndex(t), nil, 1)
	if m := spendMinTR.FindStringSubmatch(t); m != nil {
		add(segment.TotalSpend{Type: "total_spend", Min: num(strings.ReplaceAll(m[1], ".", "")),
			WithinDays: windowBeforeTR(t, spendMinTR.FindStringIndex(t)[0])})
	}
	if loc := signupReTR.FindStringIndex(t); loc != nil {
		if d := windowBeforeTR(t, loc[0]); d != nil {
			add(segment.Signup{Type: "signup", MaxDaysAgo: d})
		}
	}
	if conds == nil && everyoneReTR.MatchString(t) {
		add(segment.Everyone{Type: "everyone"})
	}

	return conds
}

// windowBeforeTR returns the last time window mentioned before pos, in days.
func windowBeforeTR(t string, pos int) *int {
	var days *int
	for _, m := range windowReTR.FindAllStringSubmatchIndex(t, -1) {
		if m[0] > pos {
			break
		}
		n := *num(t[m[2]:m[3]]) * map[string]int{"gun": 1, "hafta": 7, "ay": 30, "yil": 365}[t[m[4]:m[5]]]
		days = &n
	}
	return days
}
