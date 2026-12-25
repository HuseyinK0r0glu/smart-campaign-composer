package composer

import (
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// fieldStream reads a flat JSON object of string values as it arrives and
// reports each value's text incrementally, so the UI can show copy while the
// model is still writing. It is display-only: the stored content always comes
// from a strict parse of the complete document.
type fieldStream struct {
	emit   func(field, text string)
	inStr  bool
	isVal  bool   // the current or next string is a value
	esc    string // pending escape sequence, starting with '\'
	high   rune   // pending UTF-16 high surrogate
	key    strings.Builder
	val    strings.Builder
	broken bool
}

func (f *fieldStream) feed(chunk string) {
	for _, r := range chunk {
		if f.broken {
			return
		}
		f.step(r)
	}
	f.flush()
}

func (f *fieldStream) step(r rune) {
	switch {
	case !f.inStr:
		switch r {
		case '"':
			f.inStr = true
			if !f.isVal {
				f.key.Reset()
			}
		case ':':
			f.isVal = true
		case ',':
			f.isVal = false
		}
	case f.esc != "":
		f.esc += string(r)
		f.unescape()
	case r == '\\':
		f.esc = `\`
	case r == '"':
		f.flush()
		f.inStr = false
	default:
		f.put(r)
	}
}

func (f *fieldStream) unescape() {
	c := f.esc[1]
	if c != 'u' {
		if i := strings.IndexByte(`"\/bfnrt`, c); i >= 0 {
			f.put(rune("\"\\/\b\f\n\r\t"[i]))
			f.esc = ""
			return
		}
		f.broken = true
		return
	}
	if len(f.esc) < 6 {
		return
	}
	n, err := strconv.ParseUint(f.esc[2:], 16, 16)
	if err != nil {
		f.broken = true
		return
	}
	f.esc = ""
	r := rune(n)
	switch {
	case f.high != 0:
		r = utf16.DecodeRune(f.high, r)
		f.high = 0
	case utf16.IsSurrogate(r):
		f.high = r
		return
	}
	f.put(r)
}

func (f *fieldStream) put(r rune) {
	if r == utf8.RuneError {
		return
	}
	if f.isVal {
		f.val.WriteRune(r)
	} else {
		f.key.WriteRune(r)
	}
}

func (f *fieldStream) flush() {
	if f.val.Len() > 0 {
		f.emit(f.key.String(), f.val.String())
		f.val.Reset()
	}
}
