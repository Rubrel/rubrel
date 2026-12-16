package humaapi

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/rubrel/rubrel/core/api"
)

func registerMedia(a huma.API, h *api.Handlers) {
	const (
		assets = "/assets"
		asset  = assets + "/{asset}"
		crop   = asset + "/crops/{name}"
		ok     = http.StatusOK
	)
	huma.Register(a, op("listAssets", http.MethodGet, assets, "List and search the media library", "Media", ok, 403, 404, 422), h.ListAssets)
	huma.Register(a, op("getAsset", http.MethodGet, asset, "Get a file of the media library", "Media", ok, 404), h.GetAsset)
	huma.Register(a, op("updateAsset", http.MethodPatch, asset, "Describe a file: alternative text and usage rights", "Media", ok, 403, 404, 413, 422), h.UpdateAsset)
	huma.Register(a, op("deleteAsset", http.MethodDelete, asset, "Delete a file", "Media", http.StatusNoContent, 403, 404, 409), h.DeleteAsset)
	huma.Register(a, op("listAssetUsages", http.MethodGet, asset+"/usages", "List the entries that use a file", "Media", ok, 403, 404), h.ListUsages)
	huma.Register(a, op("setAssetFocalPoint", http.MethodPut, asset+"/focal-point", "Move an image's focal point", "Media", ok, 403, 404, 413, 422), h.SetFocalPoint)
	huma.Register(a, op("setAssetCrop", http.MethodPut, crop, "Set what a format shows of an image", "Media", ok, 403, 404, 413, 422), h.SetCrop)
	huma.Register(a, op("removeAssetCrop", http.MethodDelete, crop, "Go back to the automatic crop", "Media", ok, 403, 404), h.RemoveCrop)
	huma.Register(a, op("listSimilarAssets", http.MethodGet, asset+"/similar", "List the images that look like one", "Media", ok, 403, 404), h.ListSimilarAssets)
	const libraries, library = "/asset-libraries", "/asset-libraries/{handle}"
	huma.Register(a, op("listAssetLibraries", http.MethodGet, libraries, "List the media libraries and their metadata fields", "Media", ok, 403, 404), h.ListAssetLibraries)
	huma.Register(a, op("createAssetLibrary", http.MethodPost, libraries, "Create a media library", "Media", http.StatusCreated, 403, 404, 409, 413, 422), h.CreateAssetLibrary)
	huma.Register(a, op("updateAssetLibrary", http.MethodPut, library, "Rename a media library or change its metadata fields", "Media", ok, 403, 404, 413, 422), h.UpdateAssetLibrary)
	huma.Register(a, op("deleteAssetLibrary", http.MethodDelete, library, "Delete an empty media library", "Media", http.StatusNoContent, 403, 404, 409), h.DeleteAssetLibrary)
	const searches = "/asset-searches"
	huma.Register(a, op("listAssetSearches", http.MethodGet, searches, "List the smart collections of the media library", "Media", ok, 403, 404), h.ListAssetSearches)
	huma.Register(a, op("createAssetSearch", http.MethodPost, searches, "Save a search as a smart collection", "Media", http.StatusCreated, 403, 404, 413, 422), h.CreateAssetSearch)
	huma.Register(a, op("deleteAssetSearch", http.MethodDelete, searches+"/{search}", "Delete a smart collection", "Media", http.StatusNoContent, 403, 404), h.DeleteAssetSearch)
}
