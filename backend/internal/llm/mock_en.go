package llm

import (
	"regexp"
	"strings"

	"campaign-composer/internal/segment"
)

var (
	windowReEN   = regexp.MustCompile(`(?:(?:last|past) (?:(\d+) )?|(?:for|in|within) (?:over |more than )?(\d+) )(day|week|month|year)s?\b`)
	cartReEN     = regexp.MustCompile(`\b(add|put|left|leave|leaving|abandon|forgot)\w* (?:\S+ ){0,6}?(?:cart|basket)`)
	buyNegReEN   = regexp.MustCompile(`\b(?:not|never|without|\w+n['’]t|didnt|havent|hasnt) (?:\w+ ){0,3}?(?:purchas|buy|bought|order|shop)\w*`)
	buyPosReEN   = regexp.MustCompile(`\b(?:purchased|bought|ordered|shopped|made (?:\w+ ){0,3}?(?:purchase|order)s?)\b`)
	visitNegReEN = regexp.MustCompile(`\b(?:not|never|\w+n['’]t|didnt|havent|hasnt) visit\w*`)
	visitPosReEN = regexp.MustCompile(`\bvisited\b`)
	countReEN    = regexp.MustCompile(`at least (\d+) (?:times|purchases|orders)`)
	signupReEN   = regexp.MustCompile(`\b(?:signed up|joined|registered)\b`)
	ageBetweenEN = regexp.MustCompile(`\b(?:aged?|ages|between) (?:between )?(\d{2}) ?(?:-|–|to|and) ?(\d{2})\b`)
	ageFromEN    = regexp.MustCompile(`\b(\d{2})(?:\+| (?:and|or) (?:over|older|above))`)
	ageOverEN    = regexp.MustCompile(`\b(?:older than|(?:aged|men|women|users|customers|people|members) (?:over|above)) (\d{2})\b`)
	ageUpToEN    = regexp.MustCompile(`\b(\d{2}) (?:and|or) (?:under|younger|below)`)
	ageUnderEN   = regexp.MustCompile(`\b(?:younger than|(?:aged|men|women|users|customers|people|members) (?:under|below)) (\d{2})\b`)
	spendMinEN   = regexp.MustCompile(`\bspent (?:at least|over|more than|above) (\d+(?:[.,]\d{3})*) ?(?:tl|lira)\b`)
	everyoneReEN = regexp.MustCompile(`\b(?:everyone|everybody|all (?:of )?(?:our )?(?:users|customers|members))\b`)
	excludeReEN  = regexp.MustCompile(`\b(?:outside(?: of)?|except(?: for)?|excluding|not in|other than) (?:\w+(?:, | and | or ))*$`)
	negatedReEN  = regexp.MustCompile(`\b(?:not|never|\w+n['’]t|didnt|havent|hasnt) $`)
	femaleReEN   = regexp.MustCompile(`\b(?:women|female)\b`)
	maleReEN     = regexp.MustCompile(`\b(?:men|male)\b`)
	categoryReEN = []struct {
		re  *regexp.Regexp
		key string
	}{
		{regexp.MustCompile(`\belectronic`), "electronics"}, {regexp.MustCompile(`\b(?:fashion|cloth)`), "fashion"},
		{regexp.MustCompile(`\b(?:beauty|cosmetic)`), "beauty"}, {regexp.MustCompile(`\b(?:home and living|furniture)`), "home"},
		{regexp.MustCompile(`\bsports?\b`), "sports"}, {regexp.MustCompile(`\bbooks?\b`), "books"},
	}
)

// conditionsEN reads the audience of a brief in English. t is folded.
func conditionsEN(t string) []segment.Condition {
	var conds []segment.Condition
	add := func(v any) { conds = appendCondition(conds, v) }

	var in, out []string
	for _, city := range segment.Cities {
		loc := regexp.MustCompile(`\b` + segment.Fold(city) + `\b`).FindStringIndex(t)
		switch {
		case loc == nil:
		case excludeReEN.MatchString(t[:loc[0]]):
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
	if femaleReEN.MatchString(t) {
		add(segment.Gender{Type: "gender", Value: "female"})
	} else if maleReEN.MatchString(t) {
		add(segment.Gender{Type: "gender", Value: "male"})
	}
	if m := ageBetweenEN.FindStringSubmatch(t); m != nil {
		add(segment.Age{Type: "age", Min: num(m[1]), Max: num(m[2])})
	} else if m := ageFromEN.FindStringSubmatch(t); m != nil {
		add(segment.Age{Type: "age", Min: num(m[1])})
	} else if m := ageOverEN.FindStringSubmatch(t); m != nil {
		n := *num(m[1]) + 1
		add(segment.Age{Type: "age", Min: &n})
	} else if m := ageUpToEN.FindStringSubmatch(t); m != nil {
		add(segment.Age{Type: "age", Max: num(m[1])})
	} else if m := ageUnderEN.FindStringSubmatch(t); m != nil {
		n := *num(m[1]) - 1
		add(segment.Age{Type: "age", Max: &n})
	}

	var category *string
	for _, c := range categoryReEN {
		if c.re.MatchString(t) {
			category = &c.key
			break
		}
	}

	// Every behaviour is located first, because a time window belongs to the
	// behaviour it follows.
	cart := cartReEN.FindStringSubmatchIndex(t)
	buyNeg, visitNeg := buyNegReEN.FindStringIndex(t), visitNegReEN.FindStringIndex(t)
	buyPos, visitPos := outside(buyPosReEN, t, buyNeg), outside(visitPosReEN, t, visitNeg)
	spend, signup := spendMinEN.FindStringSubmatchIndex(t), signupReEN.FindStringIndex(t)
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
		window := windowForEN(t, loc[0], starts)
		if strings.HasPrefix(t[loc[0]:], "never") {
			window = nil
		}
		add(segment.Event{Type: "event", Event: name, Performed: performed, WithinDays: window, Category: cat, MinCount: count})
	}
	if cart != nil {
		event("add_to_cart", !negatedReEN.MatchString(t[:cart[0]]), cart, category, 1)
		if verb := t[cart[2]:cart[3]]; buyNeg == nil && verb != "add" && verb != "put" {
			event("purchase", false, cart, nil, 1) // abandoning a cart implies not buying
		}
	}
	event("purchase", false, buyNeg, nil, 1)
	count := 1
	if m := countReEN.FindStringSubmatch(t); m != nil {
		count = *num(m[1])
	}
	event("purchase", true, buyPos, category, count)
	event("visit", false, visitNeg, nil, 1)
	event("visit", true, visitPos, nil, 1)
	if spend != nil {
		amount := strings.NewReplacer(".", "", ",", "").Replace(t[spend[2]:spend[3]])
		add(segment.TotalSpend{Type: "total_spend", Min: num(amount), WithinDays: windowForEN(t, spend[0], starts)})
	}
	if signup != nil {
		if d := windowForEN(t, signup[0], starts); d != nil {
			add(segment.Signup{Type: "signup", MaxDaysAgo: d})
		}
	}
	if conds == nil && everyoneReEN.MatchString(t) {
		add(segment.Everyone{Type: "everyone"})
	}

	return conds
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

// windowForEN returns the time window, in days, of the behaviour at pos: the first
// window between it and the next behaviour. A behaviour without one of its own
// shares the closest earlier window ("added to cart in the last 30 days but did
// not buy") or else the next one ("added to cart but did not buy in ...").
func windowForEN(t string, pos int, starts []int) *int {
	next := len(t)
	for _, s := range starts {
		if s > pos && s < next {
			next = s
		}
	}
	var before, after *int
	for _, m := range windowReEN.FindAllStringSubmatchIndex(t, -1) {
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
