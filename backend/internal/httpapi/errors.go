package httpapi

import (
	"errors"
	"unicode"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/llm"
)

// publicError returns a message that is safe and useful to show. Details stay
// in the server log.
func publicError(err error) string {
	var api *llm.APIError
	switch {
	case errors.As(err, &api):
		return sentence(api)
	case errors.Is(err, llm.ErrRefused):
		return "AI bu isteği yanıtlamayı reddetti. Brief'i değiştirip tekrar dene."
	case errors.Is(err, composer.ErrInvalidOutput):
		return sentence(err)
	default:
		return "Kampanya hazırlanamadı, tekrar dene."
	}
}

// sentence turns an error string into a sentence.
func sentence(err error) string {
	r := []rune(err.Error())
	r[0] = unicode.TurkishCase.ToUpper(r[0])
	return string(r) + "."
}
