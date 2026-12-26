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
		return "The AI declined to answer this request. Change the brief and try again."
	case errors.Is(err, composer.ErrInvalidOutput):
		return sentence(err)
	default:
		return "The campaign could not be prepared, try again."
	}
}

// sentence turns an error string into a sentence.
func sentence(err error) string {
	r := []rune(err.Error())
	r[0] = unicode.ToUpper(r[0])
	return string(r) + "."
}
