package humaapi

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/rubrel/rubrel/core/api"
)

// registerEmbeds registers the providers of embedded videos (F-EDIT-01, ADR 0102).
func registerEmbeds(a huma.API, h *api.Handlers) {
	const tag, read = "Embeds", http.StatusOK
	huma.Register(a, op("getEmbedSettings", http.MethodGet, "/embeds/settings", "List the providers of embedded videos", tag, read, 404), h.GetEmbedSettings)
	huma.Register(a, op("putEmbedSettings", http.MethodPut, "/embeds/settings", "Choose the providers of embedded videos", tag, read, 403, 404, 413, 422), h.PutEmbedSettings)
	huma.Register(a, op("describeEmbed", http.MethodGet, "/embeds/video", "Read the address of a video for an editor", tag, read, 403, 404, 422), h.DescribeEmbed)
}
