package humaapi

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/rubrel/rubrel/core/api"
)

// registerSEO registers the settings for search engines and agents, and the redirects (F-SEO-01,
// F-SEO-02).
func registerSEO(a huma.API, h *api.Handlers) {
	const tag, read = "Search and agents", http.StatusOK
	huma.Register(a, op("getSeoSettings", http.MethodGet, "/seo/settings", "Get what the site tells search engines and agents", tag, read, 404), h.GetSEOSettings)
	huma.Register(a, op("putSeoSettings", http.MethodPut, "/seo/settings", "Replace what the site tells search engines and agents", tag, read, 403, 404, 413, 422), h.PutSEOSettings)
	huma.Register(a, op("listRedirects", http.MethodGet, "/redirects", "List redirects", tag, read, 404), h.ListRedirects)
	huma.Register(a, op("createRedirect", http.MethodPost, "/redirects", "Redirect a path of the site to another", tag, http.StatusCreated, 403, 404, 409, 413, 422), h.CreateRedirect)
	huma.Register(a, op("deleteRedirect", http.MethodDelete, "/redirects/{id}", "Delete a redirect", tag, http.StatusNoContent, 403, 404), h.DeleteRedirect)
}
