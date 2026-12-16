package humaapi

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/rubrel/rubrel/core/api"
)

// registerTranslations registers the languages of the site and the translations of entries (F-I18N-01).
func registerTranslations(a huma.API, h *api.Handlers, entry string) {
	const tag, read = "Languages", http.StatusOK
	huma.Register(a, op("getLocales", http.MethodGet, "/locales", "Get the languages of the site", tag, read), h.GetLocales)
	huma.Register(a, op("putLocales", http.MethodPut, "/locales", "Replace the languages of the site", tag, read, 403, 404, 409, 413, 422), h.PutLocales)
	huma.Register(a, op("listTranslations", http.MethodGet, entry+"/translations", "List an entry and its translations", tag, read, 404), h.ListTranslations)
	huma.Register(a, op("createTranslation", http.MethodPost, entry+"/translations", "Make a draft translation of an entry", tag, http.StatusCreated, 403, 404, 409, 422), h.CreateTranslation)
}
