package humaapi

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/rubrel/rubrel/core/api"
)

// maxSchemaBytes caps an import of the schema, which holds every definition of the site at once.
const maxSchemaBytes = 8 << 20

// registerModelling registers the content model of the collections (F-CONT-05, F-CONT-09).
func registerModelling(a huma.API, h *api.Handlers, collection string) {
	const tag, read = "Modelling", http.StatusOK
	huma.Register(a, op("reviseModel", http.MethodPut, collection+"/model", "Publish a new content model, or preview what it would do", tag, read, 403, 404, 409, 413, 422), h.ReviseModel)
	huma.Register(a, op("listSchemaRevisions", http.MethodGet, collection+"/schema/revisions", "List a schema's versions, newest first", tag, read, 403, 404), h.ListSchemaRevisions)
	huma.Register(a, op("revertSchema", http.MethodPost, collection+"/schema/revert", "Publish an earlier schema version again", tag, read, 403, 404, 409, 413, 422), h.RevertSchema)
	huma.Register(a, op("listEntryReferrers", http.MethodGet, collection+"/entries/{id}/references", "List where an entry is used", "Entries", read, 403, 404), h.UsedIn)
	huma.Register(a, op("listRelatedEntries", http.MethodGet, collection+"/entries/{id}/related", "List the entries related to an entry", "Entries", read, 400, 403, 404), h.ListRelated)
	huma.Register(a, op("exportSchema", http.MethodGet, "/schema/files", "Export the collections and field sets as files", tag, read, 403), h.ExportSchema)
	files := op("importSchema", http.MethodPost, "/schema/files", "Import the collections and field sets from files, or preview what it would do", tag, read, 403, 409, 413, 422)
	files.MaxBodyBytes = maxSchemaBytes
	huma.Register(a, files, h.ImportSchema)
	const sets = "/field-sets"
	huma.Register(a, op("listFieldSets", http.MethodGet, sets, "List the field sets", tag, read, 403), h.ListFieldSets)
	huma.Register(a, op("createFieldSet", http.MethodPost, sets, "Create a field set", tag, http.StatusCreated, 403, 409, 413, 422), h.CreateFieldSet)
	huma.Register(a, op("reviseFieldSet", http.MethodPut, sets+"/{set}", "Publish a field set and every collection that includes it", tag, read, 403, 404, 409, 413, 422), h.ReviseFieldSet)
	huma.Register(a, op("deleteFieldSet", http.MethodDelete, sets+"/{set}", "Delete a field set no collection includes", tag, http.StatusNoContent, 403, 404, 422), h.DeleteFieldSet)
}
