package httpapi

import (
	"errors"

	"campaign-composer/internal/composer"
	"campaign-composer/internal/i18n"
	"campaign-composer/internal/llm"
)

// publicError returns a message that is safe and useful to show. Details stay
// in the server log.
func publicError(err error, lang string) string {
	var api *llm.APIError
	switch {
	case errors.As(err, &api):
		return i18n.Text(api.Message, lang)
	case errors.Is(err, llm.ErrRefused):
		return i18n.New("The AI declined to answer this request. Change the brief and try again.").In(lang)
	case errors.Is(err, composer.ErrInvalidOutput):
		return i18n.Text(err, lang)
	default:
		return i18n.New("The campaign could not be prepared, try again.").In(lang)
	}
}
