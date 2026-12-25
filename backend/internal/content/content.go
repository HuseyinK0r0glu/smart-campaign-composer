// Package content owns the message texts: personalization, channel limits and
// the check that generated copy stays faithful to the brief.
package content

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

const (
	MaxSMS     = 160
	MaxSubject = 80
	MaxEmail   = 5000
)

const (
	SMS   = "sms"
	Email = "email"
)

// Channels lists the supported channels in display order.
var Channels = []string{SMS, Email}

// Draft is the editable content of a campaign.
type Draft struct {
	SMSBody      string `json:"sms_body"`
	EmailSubject string `json:"email_subject"`
	EmailBody    string `json:"email_body"`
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

// NameFallback replaces a missing first name.
const NameFallback = "değerli müşterimiz"

var (
	placeholder = regexp.MustCompile(`\{\{\s*([^{}]*?)\s*\}\}`)
	varNames    = []string{"first_name", "last_name", "city"}
)

func (v Vars) get(name string) string {
	switch name {
	case "first_name":
		if strings.TrimSpace(v.FirstName) == "" {
			return NameFallback
		}
		return v.FirstName
	case "last_name":
		return v.LastName
	default:
		return v.City
	}
}

// Render fills in the placeholders in a single pass: a value that itself looks
// like a placeholder is inserted literally and never expanded.
func Render(tmpl string, v Vars) string {
	return placeholder.ReplaceAllStringFunc(tmpl, func(m string) string {
		return v.get(placeholder.FindStringSubmatch(m)[1])
	})
}

// Issue is a problem with a draft. Blocking issues prevent approval.
type Issue struct {
	Field    string `json:"field"`
	Message  string `json:"message"`
	Blocking bool   `json:"blocking"`
}

// Blocking reports whether any issue prevents approval.
func Blocking(issues []Issue) bool {
	return slices.ContainsFunc(issues, func(i Issue) bool { return i.Blocking })
}

// Validate checks a draft against the channel limits. longest holds the longest
// value of each variable in the audience: a limit that only holds before
// personalization is not a limit.
func Validate(d Draft, channels []string, longest Vars) []Issue {
	issues := []Issue{}
	add := func(field, format string, a ...any) {
		issues = append(issues, Issue{field, fmt.Sprintf(format, a...), true})
	}
	check := func(field, label, text string, limit int) {
		if text == "" {
			add(field, "%s boş olamaz.", label)
			return
		}
		for _, m := range placeholder.FindAllStringSubmatch(text, -1) {
			if !slices.Contains(varNames, m[1]) {
				add(field, "{{%s}} tanınmıyor. Kullanılabilenler: {{first_name}}, {{last_name}}, {{city}}.", m[1])
			}
		}
		if rest := placeholder.ReplaceAllString(text, ""); strings.Contains(rest, "{{") || strings.Contains(rest, "}}") {
			add(field, "Kapanmamış bir kişiselleştirme parantezi var.")
		}
		if strings.ContainsFunc(text, func(r rune) bool { return unicode.IsControl(r) && r != '\n' }) {
			add(field, "Görünmeyen kontrol karakteri içeriyor.")
		}
		if n := utf8.RuneCountInString(Render(text, longest)); n > limit {
			add(field, "En uzun isimle %d karakter oluyor; sınır %d.", n, limit)
		}
	}
	if slices.Contains(channels, SMS) {
		check("sms_body", "SMS metni", d.SMSBody, MaxSMS)
	}
	if slices.Contains(channels, Email) {
		check("email_subject", "E-posta konusu", d.EmailSubject, MaxSubject)
		if strings.Contains(d.EmailSubject, "\n") {
			add("email_subject", "E-posta konusu tek satır olmalı.")
		}
		check("email_body", "E-posta metni", d.EmailBody, MaxEmail)
	}
	return issues
}

var (
	linkRe   = regexp.MustCompile(`(?i)(?:https?://|www\.)[^\s<>"')]+|\b[a-z0-9-]+(?:\.[a-z0-9-]+)*\.(?:com|net|org|io|co|shop|link|ly|info|biz|app|dev|me|tr)\b(?:/[^\s<>"')]*)?`)
	numberRe = regexp.MustCompile(`\d+(?:[.,]\d+)*`)
)

// Links returns the links in a draft.
func (d Draft) Links() []string {
	return linkRe.FindAllString(d.SMSBody+"\n"+d.EmailSubject+"\n"+d.EmailBody, -1)
}

// Grounding compares generated copy with the brief (plus any links a person added). An invented link is the main
// way an injected instruction could do harm, so it blocks approval; an invented
// number (discount, date, price) is a warning the marketer has to see.
func Grounding(brief string, addedLinks []string, d Draft, channels []string) []Issue {
	issues := []Issue{}
	known := map[string]bool{}
	plain := func(n string) string { return strings.ReplaceAll(n, ".", "") } // 1.000 = 1000
	for _, n := range numberRe.FindAllString(brief, -1) {
		known[plain(n)] = true
	}
	sources := strings.ToLower(brief + "\n" + strings.Join(addedLinks, "\n"))
	check := func(field, text string) {
		for _, l := range linkRe.FindAllString(text, -1) {
			if !strings.Contains(sources, strings.ToLower(strings.TrimRight(l, ".,;:!?"))) {
				issues = append(issues, Issue{field, fmt.Sprintf("Brief'te olmayan bir bağlantı içeriyor: %s", l), true})
			}
		}
		for _, n := range numberRe.FindAllString(linkRe.ReplaceAllString(text, ""), -1) {
			if !known[plain(n)] {
				issues = append(issues, Issue{field, fmt.Sprintf("Brief'te geçmeyen bir sayı içeriyor: %s. Doğruluğunu kontrol et.", n), false})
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
