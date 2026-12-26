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

// Mock is an offline stand-in for Claude. It reads English briefs with a handful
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
	Offer    string       `json:"offer"`
	Tone     string       `json:"tone"`
	Notes    []string     `json:"notes"`
}

var (
	windowRe   = regexp.MustCompile(`(?:(?:last|past) (?:(\d+) )?|(?:for|in|within) (?:over |more than )?(\d+) )(day|week|month|year)s?\b`)
	cartRe     = regexp.MustCompile(`\b(add|put|left|leave|leaving|abandon|forgot)\w* (?:\S+ ){0,6}?(?:cart|basket)`)
	buyNegRe   = regexp.MustCompile(`\b(?:not|never|without|\w+n['’]t|didnt|havent|hasnt) (?:\w+ ){0,3}?(?:purchas|buy|bought|order|shop)\w*`)
	buyPosRe   = regexp.MustCompile(`\b(?:purchased|bought|ordered|shopped|made (?:\w+ ){0,3}?(?:purchase|order)s?)\b`)
	visitNegRe = regexp.MustCompile(`\b(?:not|never|\w+n['’]t|didnt|havent|hasnt) visit\w*`)
	visitPosRe = regexp.MustCompile(`\bvisited\b`)
	countRe    = regexp.MustCompile(`at least (\d+) (?:times|purchases|orders)`)
	signupRe   = regexp.MustCompile(`\b(?:signed up|joined|registered)\b`)
	ageBetween = regexp.MustCompile(`\b(?:aged?|ages|between) (?:between )?(\d{2}) ?(?:-|–|to|and) ?(\d{2})\b`)
	ageFrom    = regexp.MustCompile(`\b(\d{2})(?:\+| (?:and|or) (?:over|older|above))`)
	ageOver    = regexp.MustCompile(`\b(?:older than|(?:aged|men|women|users|customers|people|members) (?:over|above)) (\d{2})\b`)
	ageUpTo    = regexp.MustCompile(`\b(\d{2}) (?:and|or) (?:under|younger|below)`)
	ageUnder   = regexp.MustCompile(`\b(?:younger than|(?:aged|men|women|users|customers|people|members) (?:under|below)) (\d{2})\b`)
	spendMin   = regexp.MustCompile(`\bspent (?:at least|over|more than|above) (\d+(?:[.,]\d{3})*) ?(?:tl|lira)\b`)
	percentRe  = regexp.MustCompile(`\b(\d{1,2}) ?(?:%|percent)`)
	amountRe   = regexp.MustCompile(`\b(\d+) ?tl (gift voucher|gift card|gift|voucher|discount|off)\b`)
	everyoneRe = regexp.MustCompile(`\b(?:everyone|everybody|all (?:of )?(?:our )?(?:users|customers|members))\b`)
	excludeRe  = regexp.MustCompile(`\b(?:outside(?: of)?|except(?: for)?|excluding|not in|other than) (?:\w+(?:, | and | or ))*$`)
	negatedRe  = regexp.MustCompile(`\b(?:not|never|\w+n['’]t|didnt|havent|hasnt) $`)
	femaleRe   = regexp.MustCompile(`\b(?:women|female)\b`)
	maleRe     = regexp.MustCompile(`\b(?:men|male)\b`)
	smsRe      = regexp.MustCompile(`\bsms\b|\btext message`)
	emailRe    = regexp.MustCompile(`\be-?mail`)
	formalRe   = regexp.MustCompile(`\bformal`)
	categoryRe = []struct {
		re  *regexp.Regexp
		key string
	}{
		{regexp.MustCompile(`\belectronic`), "electronics"}, {regexp.MustCompile(`\b(?:fashion|cloth)`), "fashion"},
		{regexp.MustCompile(`\b(?:beauty|cosmetic)`), "beauty"}, {regexp.MustCompile(`\b(?:home and living|furniture)`), "home"},
		{regexp.MustCompile(`\bsports?\b`), "sports"}, {regexp.MustCompile(`\bbooks?\b`), "books"},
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
		loc := regexp.MustCompile(`\b` + segment.Fold(city) + `\b`).FindStringIndex(t)
		switch {
		case loc == nil:
		case excludeRe.MatchString(t[:loc[0]]):
			out = append(out, city)
		default:
			in = append(in, city)
		}
	}
	if in != nil {
		add(segment.City{Type: "city", Op: "in", Values: in})
	}
	if out != nil {
		add(segment.City{Type: "city", Op: "not_in", Values: out})
	}
	if femaleRe.MatchString(t) {
		add(segment.Gender{Type: "gender", Value: "female"})
	} else if maleRe.MatchString(t) {
		add(segment.Gender{Type: "gender", Value: "male"})
	}
	if m := ageBetween.FindStringSubmatch(t); m != nil {
		add(segment.Age{Type: "age", Min: num(m[1]), Max: num(m[2])})
	} else if m := ageFrom.FindStringSubmatch(t); m != nil {
		add(segment.Age{Type: "age", Min: num(m[1])})
	} else if m := ageOver.FindStringSubmatch(t); m != nil {
		n := *num(m[1]) + 1
		add(segment.Age{Type: "age", Min: &n})
	} else if m := ageUpTo.FindStringSubmatch(t); m != nil {
		add(segment.Age{Type: "age", Max: num(m[1])})
	} else if m := ageUnder.FindStringSubmatch(t); m != nil {
		n := *num(m[1]) - 1
		add(segment.Age{Type: "age", Max: &n})
	}

	var category *string
	for _, c := range categoryRe {
		if c.re.MatchString(t) {
			category = &c.key
			break
		}
	}

	// Every behaviour is located first, because a time window belongs to the
	// behaviour it follows.
	cart := cartRe.FindStringSubmatchIndex(t)
	buyNeg, visitNeg := buyNegRe.FindStringIndex(t), visitNegRe.FindStringIndex(t)
	buyPos, visitPos := outside(buyPosRe, t, buyNeg), outside(visitPosRe, t, visitNeg)
	spend, signup := spendMin.FindStringSubmatchIndex(t), signupRe.FindStringIndex(t)
	var starts []int
	for _, loc := range [][]int{cart, buyNeg, buyPos, visitNeg, visitPos, spend, signup} {
		if loc != nil {
			starts = append(starts, loc[0])
		}
	}
	event := func(name string, performed bool, loc []int, cat *string, count int) {
		if loc == nil {
			return
		}
		window := windowFor(t, loc[0], starts)
		if strings.HasPrefix(t[loc[0]:], "never") {
			window = nil
		}
		add(segment.Event{Type: "event", Event: name, Performed: performed, WithinDays: window, Category: cat, MinCount: count})
	}
	if cart != nil {
		event("add_to_cart", !negatedRe.MatchString(t[:cart[0]]), cart, category, 1)
		if verb := t[cart[2]:cart[3]]; buyNeg == nil && verb != "add" && verb != "put" {
			event("purchase", false, cart, nil, 1) // abandoning a cart implies not buying
		}
	}
	event("purchase", false, buyNeg, nil, 1)
	count := 1
	if m := countRe.FindStringSubmatch(t); m != nil {
		count = *num(m[1])
	}
	event("purchase", true, buyPos, category, count)
	event("visit", false, visitNeg, nil, 1)
	event("visit", true, visitPos, nil, 1)
	if spend != nil {
		amount := strings.NewReplacer(".", "", ",", "").Replace(t[spend[2]:spend[3]])
		add(segment.TotalSpend{Type: "total_spend", Min: num(amount), WithinDays: windowFor(t, spend[0], starts)})
	}
	if signup != nil {
		if d := windowFor(t, signup[0], starts); d != nil {
			add(segment.Signup{Type: "signup", MaxDaysAgo: d})
		}
	}
	if conds == nil && everyoneRe.MatchString(t) {
		add(segment.Everyone{Type: "everyone"})
	}

	a := analysis{Decision: "ok", Channels: []string{"sms", "email"}, Offer: mockOffer(t), Tone: "friendly and short", Notes: []string{}}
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
		a.Rule = segment.Rule{AnyOf: []segment.Group{}}
		return a
	}
	a.Rule = segment.Rule{AnyOf: []segment.Group{{AllOf: conds}}}
	return a
}

// outside returns the first match of re that does not overlap the span skip, so
// that "bought" inside "have not bought" is not read as a purchase.
func outside(re *regexp.Regexp, t string, skip []int) []int {
	for _, loc := range re.FindAllStringIndex(t, -1) {
		if skip == nil || loc[1] <= skip[0] || loc[0] >= skip[1] {
			return loc
		}
	}
	return nil
}

// windowFor returns the time window, in days, of the behaviour at pos: the first
// window between it and the next behaviour. A behaviour without one of its own
// shares the closest earlier window ("added to cart in the last 30 days but did
// not buy") or else the next one ("added to cart but did not buy in ...").
func windowFor(t string, pos int, starts []int) *int {
	next := len(t)
	for _, s := range starts {
		if s > pos && s < next {
			next = s
		}
	}
	var before, after *int
	for _, m := range windowRe.FindAllStringSubmatchIndex(t, -1) {
		n := 1 // "the last week"
		for _, g := range []int{2, 4} {
			if m[g] >= 0 {
				n = *num(t[m[g]:m[g+1]])
			}
		}
		n *= map[string]int{"day": 1, "week": 7, "month": 30, "year": 365}[t[m[6]:m[7]]]
		switch {
		case m[0] < pos:
			before = &n
		case m[0] < next:
			return &n
		case after == nil:
			after = &n
		}
	}
	if before != nil {
		return before
	}
	return after
}

func mockOffer(t string) string {
	if m := percentRe.FindStringSubmatch(t); m != nil {
		return m[1] + "% off"
	}
	if m := amountRe.FindStringSubmatch(t); m != nil {
		return m[1] + " TL " + m[2]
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
	hook, subject := "we have some news for you", "We have some news for you"
	switch {
	case cartRe.MatchString(t):
		hook, subject = "the items in your cart are waiting for you", "Your cart is waiting for you"
	case buyNegRe.MatchString(t) || visitNegRe.MatchString(t):
		hook, subject = "we miss you", "We miss you"
	case buyPosRe.MatchString(t) || spendMin.MatchString(t):
		hook, subject = "thank you for choosing us", "Thank you for choosing us"
	}
	deal, dealMail := "", "Come and have a look whenever you like."
	if offer != "" {
		subject += ": " + offer
		deal = " Just for you: " + offer + "."
		dealMail = "We have an offer just for you: " + offer + ". Come back whenever you are ready."
	}
	greet := "Hi {{first_name}}"
	if formalRe.MatchString(t) {
		greet = "Dear {{first_name}} {{last_name}}"
	}
	return mockDraft{
		SMSBody:      greet + ", " + hook + "." + deal,
		EmailSubject: subject,
		EmailBody:    greet + ",\n\n" + strings.ToUpper(hook[:1]) + hook[1:] + ".\n\n" + dealMail + "\n\nBest wishes",
	}
}

func num(s string) *int {
	n, _ := strconv.Atoi(s)
	return &n
}
