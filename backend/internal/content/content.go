// Package content owns the message texts: personalization, channel limits and
// the check that generated copy stays faithful to the brief.
package content

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"campaign-composer/internal/contract"
	"campaign-composer/internal/i18n"

	"golang.org/x/text/unicode/norm"
)

const (
	MaxSMS     = 160
	MaxSubject = 80
	MaxEmail   = 5000
)

const (
	SMS   = string(contract.ChannelSms)
	Email = string(contract.ChannelEmail)
)

// Channels lists the supported channels in display order.
var Channels = []string{SMS, Email}

// Draft is the editable content of a campaign.
type Draft struct {
	SMSBody      string `json:"sms_body"`
	EmailSubject string `json:"email_subject"`
	EmailBody    string `json:"email_body"`
}

// Key tells the texts of one campaign apart.
type Key struct {
	Language string `json:"language"`
	Variant  string `json:"variant,omitempty"` // of an A/B test; empty without one
}

// Variants of an A/B test.
var Variants = []string{"a", "b"}

// Prefix is what the model's output fields of this text start with.
func (k Key) Prefix() string {
	if k.Variant != "" {
		return k.Variant + "_" + k.Language + "_"
	}
	return k.Language + "_"
}

// Text is the copy for one part of the audience.
type Text struct {
	Key
	Draft
}

// Target is who a text is for: the channels it is needed on and the longest
// value of each variable among its recipients.
type Target struct {
	Key
	Channels []string
	Longest  Vars
}

// Find returns the text with key k, or an empty one.
func Find(texts []Text, k Key) Text {
	for _, t := range texts {
		if t.Key == k {
			return t
		}
	}
	return Text{Key: k}
}

// Links returns the links in all texts.
func Links(texts []Text) (links []string) {
	for _, t := range texts {
		links = append(links, t.Links()...)
	}
	return links
}

// Normalize composes Unicode (so "ş" counts as one character everywhere) and
// trims outer whitespace.
func (d Draft) Normalize() Draft {
	clean := func(s string) string {
		return strings.TrimSpace(norm.NFC.String(strings.ReplaceAll(s, "\r\n", "\n")))
	}
	return Draft{clean(d.SMSBody), clean(d.EmailSubject), clean(d.EmailBody)}
}

// Vars are the personalization values of one recipient.
type Vars struct {
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	City      string `json:"city"`
}

var (
	placeholder = regexp.MustCompile(`\{\{\s*([^{}]*?)\s*\}\}`)
	varNames    = []string{"first_name", "last_name", "city"}
)

func (v Vars) get(name, lang string) string {
	switch name {
	case "first_name":
		if strings.TrimSpace(v.FirstName) == "" {
			return i18n.NameFallback(lang)
		}
		return v.FirstName
	case "last_name":
		return v.LastName
	default:
		return i18n.City(v.City, lang)
	}
}

// Render fills in the placeholders in a single pass: a value that itself looks
// like a placeholder is inserted literally and never expanded. lang is the
// language the message is written in.
func Render(tmpl string, v Vars, lang string) string {
	return placeholder.ReplaceAllStringFunc(tmpl, func(m string) string {
		return v.get(placeholder.FindStringSubmatch(m)[1], lang)
	})
}

// Issue is a problem with a draft. Blocking issues prevent approval.
type Issue struct {
	Key
	Field    string
	Message  *i18n.Msg
	Blocking bool
}

// Blocking reports whether any issue prevents approval.
func Blocking(issues []Issue) bool {
	return slices.ContainsFunc(issues, func(i Issue) bool { return i.Blocking })
}

// Validate checks a draft against the channel limits. longest holds the longest
// value of each variable in the audience: a limit that only holds before
// personalization is not a limit.
func Validate(d Draft, channels []string, longest Vars, lang string) []Issue {
	issues := []Issue{}
	add := func(field string, m *i18n.Msg) {
		issues = append(issues, Issue{Field: field, Message: m, Blocking: true})
	}
	check := func(field string, label *i18n.Msg, text string, limit int) {
		if text == "" {
			add(field, i18n.New("%s cannot be empty.", label))
			return
		}
		for _, m := range placeholder.FindAllStringSubmatch(text, -1) {
			if !slices.Contains(varNames, m[1]) {
				add(field, i18n.New("{{%s}} is not recognised. Available: {{first_name}}, {{last_name}}, {{city}}.", m[1]))
			}
		}
		if rest := placeholder.ReplaceAllString(text, ""); strings.Contains(rest, "{{") || strings.Contains(rest, "}}") {
			add(field, i18n.New("A personalization bracket is not closed."))
		}
		if strings.ContainsFunc(text, func(r rune) bool { return unicode.IsControl(r) && r != '\n' }) {
			add(field, i18n.New("Contains an invisible control character."))
		}
		if n := utf8.RuneCountInString(Render(text, longest, lang)); n > limit {
			add(field, i18n.New("Comes to %d characters with the longest name; the limit is %d.", n, limit))
		}
	}
	if slices.Contains(channels, SMS) {
		check("sms_body", i18n.New("SMS text"), d.SMSBody, MaxSMS)
	}
	if slices.Contains(channels, Email) {
		check("email_subject", i18n.New("Email subject"), d.EmailSubject, MaxSubject)
		if strings.Contains(d.EmailSubject, "\n") {
			add("email_subject", i18n.New("The email subject must be a single line."))
		}
		check("email_body", i18n.New("Email body"), d.EmailBody, MaxEmail)
	}
	return issues
}

var (
	// A link with a scheme or www., or a bare domain with a known ending. A bare
	// domain is read to its end, so that shop.com.example.xyz is not shop.com.
	linkRe = regexp.MustCompile(`(?i)(?:https?://|www\.)` + linkRest + `+|[\p{L}\p{N}-]+(?:\.[\p{L}\p{N}-]+)*` +
		`\.(?:com|net|org|io|co|shop|link|ly|info|biz|app|dev|me|tr)\b(?:\.[\p{L}\p{N}-]+)*(?::\d+)?(?:[/?#]` + linkRest + `*)?`)
	numberRe = regexp.MustCompile(`\d+(?:[.,]\d+)*`)
	// 5,000 and 5.000 mean 5000, but 5.5 stays 5.5
	thousands = regexp.MustCompile(`[.,](\d{3})\b`)

	percentSign   = regexp.MustCompile(`[%％]`)
	percentBefore = regexp.MustCompile(`(?i)\byüzde\s*$`)
	percentAfter  = regexp.MustCompile(`(?i)^\s*per\s?cent\b`)
)

// number is a number in a text and whether it is written as a percentage.
type number struct {
	text    string // as written
	value   string // comparable: 5,000 is 5000 and 12,5 is 12.5
	percent bool
}

// numbers finds the numbers of a text outside its links. A percentage is %30,
// 30%, yüzde 30 or 30 percent, and both ends of a range such as %10-20.
func numbers(text string) []number {
	text = linkRe.ReplaceAllString(text, " ")
	spans := numberRe.FindAllStringIndex(text, -1)
	found := make([]number, len(spans))
	for i, s := range spans {
		n := text[s[0]:s[1]]
		found[i] = number{
			text:    n,
			value:   strings.ReplaceAll(thousands.ReplaceAllString(n, "$1"), ",", "."),
			percent: percentBefore.MatchString(text[:s[0]]) || percentAfter.MatchString(text[s[1]:]),
		}
	}
	// Each sign belongs to one number: the one it touches, the following one
	// first, so that 10 is the percentage in "30 %10".
	for _, sign := range percentSign.FindAllStringIndex(text, -1) {
		before, after := -1, -1
		for i, s := range spans {
			if s[1] <= sign[0] && strings.TrimSpace(text[s[1]:sign[0]]) == "" {
				before = i
			}
			if s[0] >= sign[1] && strings.TrimSpace(text[sign[1]:s[0]]) == "" {
				after = i
			}
		}
		switch {
		case after >= 0 && spans[after][0] == sign[1]:
			found[after].percent = true
		case before >= 0 && spans[before][1] == sign[0]:
			found[before].percent = true
		case after >= 0:
			found[after].percent = true
		case before >= 0:
			found[before].percent = true
		}
	}
	dash := func(i int) bool { // is number i joined to the next one by a dash?
		between := strings.Trim(text[spans[i][1]:spans[i+1][0]], "%％")
		return between == "-" || between == "–"
	}
	written := slices.Clone(found)
	for i := 0; i+1 < len(found); i++ {
		if dash(i) && (written[i].percent || written[i+1].percent) {
			found[i].percent, found[i+1].percent = true, true
		}
	}
	return found
}

// linkRest is a character that can continue a link: not a space, a bracket or a quote.
const linkRest = `[^\s<>"'‘’“”)]`

// LinkKey is what two links are compared by. The scheme, www., the case of the
// host, a closing slash and punctuation after the link do not matter; the path,
// the query and the fragment do, exactly.
func LinkKey(link string) string {
	link = strings.TrimRight(link, ".,;:!?…]}")
	if scheme, rest, ok := strings.Cut(link, "://"); ok && (strings.EqualFold(scheme, "http") || strings.EqualFold(scheme, "https")) {
		link = rest
	}
	host, tail := link, ""
	if i := strings.IndexAny(link, "/?#"); i >= 0 {
		host, tail = link[:i], link[i:]
	}
	host = strings.TrimRight(strings.TrimPrefix(strings.ToLower(host), "www."), ".")
	path, query := tail, ""
	if i := strings.IndexAny(tail, "?#"); i >= 0 {
		path, query = tail[:i], tail[i:]
	}
	return host + strings.TrimRight(path, "/") + query
}

// SameVariants warns when the two sides of an A/B test say the same thing on a
// channel, because such a test cannot show anything.
func SameVariants(texts []Text, targets []Target) []Issue {
	issues := []Issue{}
	for _, t := range targets {
		if t.Variant != Variants[1] {
			continue
		}
		b, a := Find(texts, t.Key), Find(texts, Key{t.Language, Variants[0]})
		m := i18n.New("Variants A and B are the same here, so the test compares nothing.")
		if slices.Contains(t.Channels, SMS) && a.SMSBody == b.SMSBody {
			issues = append(issues, Issue{Key: t.Key, Field: "sms_body", Message: m})
		}
		if slices.Contains(t.Channels, Email) && a.EmailSubject == b.EmailSubject && a.EmailBody == b.EmailBody {
			issues = append(issues, Issue{Key: t.Key, Field: "email_body", Message: m})
		}
	}
	return issues
}

// Links returns the links in a draft.
func (d Draft) Links() []string {
	return linkRe.FindAllString(d.SMSBody+"\n"+d.EmailSubject+"\n"+d.EmailBody, -1)
}

// Grounding compares generated copy with the brief (plus any links a person added). An invented link is the main
// way an injected instruction could do harm, so it blocks approval; an invented
// number (discount, date, price) is a warning the marketer has to see. A
// percentage in the copy has to be a percentage in the brief: the 30 of "30
// days" does not allow a 30% discount.
func Grounding(brief string, addedLinks []string, d Draft, channels []string) []Issue {
	issues := []Issue{}
	known, percentages := map[string]bool{}, map[string]bool{}
	for _, l := range linkRe.FindAllString(brief, -1) {
		for _, n := range numberRe.FindAllString(l, -1) {
			known[n] = true
		}
	}
	for _, n := range numbers(brief) {
		known[n.value] = true
		percentages[n.value] = percentages[n.value] || n.percent
	}
	links := map[string]bool{}
	for _, l := range linkRe.FindAllString(brief+"\n"+strings.Join(addedLinks, "\n"), -1) {
		links[LinkKey(l)] = true
	}
	check := func(field, text string) {
		for _, l := range linkRe.FindAllString(text, -1) {
			if !links[LinkKey(l)] {
				issues = append(issues, Issue{Field: field, Message: i18n.New("Contains a link that is not in the brief: %s", l), Blocking: true})
			}
		}
		for _, n := range numbers(text) {
			switch {
			case n.percent && !percentages[n.value]:
				issues = append(issues, Issue{Field: field, Message: i18n.New("Contains a percentage that is not in the brief: %s%%. Check that it is correct.", n.text)})
			case !n.percent && !known[n.value]:
				issues = append(issues, Issue{Field: field, Message: i18n.New("Contains a number that is not in the brief: %s. Check that it is correct.", n.text)})
			}
		}
	}
	if slices.Contains(channels, SMS) {
		check("sms_body", d.SMSBody)
	}
	if slices.Contains(channels, Email) {
		check("email_subject", d.EmailSubject)
		check("email_body", d.EmailBody)
	}
	return issues
}
