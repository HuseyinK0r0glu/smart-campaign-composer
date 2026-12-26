// Package i18n holds the two languages of the product, English and Turkish.
//
// Text for people is written in English in the code, wrapped in New, and is
// translated only when it is shown. The English text is the key into the Turkish
// catalogue; a test checks that no text is missing there.
package i18n

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

const (
	EN = "en"
	TR = "tr"
)

// Languages lists the supported languages.
var Languages = []string{EN, TR}

// FromHeader picks the language from an Accept-Language header. The first entry
// decides; anything that is not Turkish gets English.
func FromHeader(h string) string {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(h)), TR) {
		return TR
	}
	return EN
}

// Msg is a translatable text. It is an error too, so it can travel as one.
type Msg struct {
	format string
	args   []any
}

func New(format string, args ...any) *Msg { return &Msg{format, args} }

// In returns the text in lang. Arguments that are messages are translated too.
func (m *Msg) In(lang string) string {
	format := m.format
	if lang == TR {
		if t, ok := turkish[format]; ok {
			format = t
		}
	}
	if len(m.args) == 0 {
		return format
	}
	args := make([]any, len(m.args))
	for i, a := range m.args {
		if inner, ok := a.(*Msg); ok {
			a = inner.In(lang)
		}
		args[i] = a
	}
	return fmt.Sprintf(format, args...)
}

func (m *Msg) Error() string { return m.In(EN) }

// Text returns the message carried by err as a sentence in lang.
func Text(err error, lang string) string {
	text := err.Error()
	var m *Msg
	if errors.As(err, &m) {
		text = m.In(lang)
	}
	r := []rune(text)
	if lang == TR {
		r[0] = unicode.TurkishCase.ToUpper(r[0]) // i becomes İ
	} else {
		r[0] = unicode.ToUpper(r[0])
	}
	if strings.ContainsRune(".!?", r[len(r)-1]) {
		return string(r)
	}
	return string(r) + "."
}

// NameFallback replaces a missing first name in a message written in lang.
func NameFallback(lang string) string {
	if lang == TR {
		return "değerli müşterimiz"
	}
	return "valued customer"
}

// City returns a province name as written in lang. The database holds the
// English form of the two names that differ.
func City(name, lang string) string {
	if lang == TR {
		switch name {
		case "Istanbul":
			return "İstanbul"
		case "Izmir":
			return "İzmir"
		}
	}
	return name
}
