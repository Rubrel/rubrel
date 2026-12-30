// Package humaapi serves core/api with Huma (ADR 0005), which validates requests against the
// handlers' types and generates the OpenAPI 3.1 document. It is the only package that imports Huma:
// handlers, types and the error format stay ours, so Huma can be replaced without touching them.
package humaapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/rubrel/rubrel/core/api"
	"github.com/rubrel/rubrel/core/problem"
)

// Prefix is the path of the v1 API; it never breaks (Technical.md, "Versioning").
const Prefix = "/api/v1"

// maxBodyBytes caps request bodies; a larger body is a 413.
const maxBodyBytes = 1 << 20

var useProblems sync.Once

// useProblemsForErrors makes every error Huma writes itself (request validation, body too large,
// unsupported media type…) an ADR 0011 problem. Huma reads these package variables, so they are set
// once, before any API is built: Huma also reflects the error type into the OpenAPI document.
func useProblemsForErrors() {
	useProblems.Do(func() {
		huma.NewError = func(status int, msg string, errs ...error) huma.StatusError {
			return problemFor(context.Background(), status, msg, errs)
		}
		huma.NewErrorWithContext = func(ctx huma.Context, status int, msg string, errs ...error) huma.StatusError {
			return problemFor(ctx.Context(), status, msg, errs)
		}
	})
}

func problemFor(ctx context.Context, status int, msg string, errs []error) *problem.Problem {
	if status >= http.StatusInternalServerError {
		// A handler error that is not a problem: log the cause, tell the client nothing about it.
		return api.Problem(ctx, errors.Join(append([]error{errors.New(msg)}, errs...)...))
	}
	p := problem.ForStatus(status, msg)
	fields, onlyParameters := fieldsOf(errs)
	if status == http.StatusUnprocessableEntity && onlyParameters {
		p = problem.New(problem.InvalidQuery, msg) // a bad parameter is a malformed query (400), not invalid data
	}
	p.Errors = fields
	return api.Problem(ctx, p)
}

// fieldsOf turns Huma's error details into problem fields: "body.data.title" becomes "/data/title".
func fieldsOf(errs []error) (fields []problem.InvalidField, onlyParameters bool) {
	onlyParameters = len(errs) > 0
	for _, err := range errs {
		var detail *huma.ErrorDetail
		if !errors.As(err, &detail) {
			detail = &huma.ErrorDetail{Message: err.Error()}
		}
		where, path, _ := strings.Cut(detail.Location, ".")
		onlyParameters = onlyParameters && (where == "query" || where == "path")
		pointer := ""
		if path != "" {
			pointer = "/" + strings.NewReplacer("~", "~0", "/", "~1", ".", "/").Replace(path)
		}
		fields = append(fields, problem.InvalidField{Pointer: pointer, Code: "invalid", Detail: detail.Message})
	}
	return fields, onlyParameters
}

// Mount registers the API on mux and serves its OpenAPI document at /api/v1/openapi.json and .yaml.
func Mount(mux *http.ServeMux, h *api.Handlers) {
	useProblemsForErrors()
	register(humago.New(mux, config(Prefix+"/openapi")), h)
}

// OpenAPI returns the OpenAPI 3.1 document of the API, as committed in api/openapi.json.
func OpenAPI() ([]byte, error) {
	useProblemsForErrors()
	a := humago.New(http.NewServeMux(), config(""))
	register(a, nil)
	doc, err := json.MarshalIndent(a.OpenAPI(), "", "  ")
	return append(doc, '\n'), err
}

func config(openAPIPath string) huma.Config {
	c := huma.DefaultConfig("Rubrel API", "1")
	c.Info.Description = "Public REST API of Rubrel: collections and their entries. Errors are RFC 9457 problems (ADR 0011)."
	// No $schema field nor Link header in responses (they would become part of the v1 contract), no
	// schema endpoint, and no documentation page loading scripts from a CDN.
	c.CreateHooks = nil
	c.SchemasPath = ""
	c.DocsPath = ""
	c.OpenAPIPath = openAPIPath
	c.RejectUnknownQueryParameters = true
	return c
}

// op describes an operation; every operation may answer with the problems of its errors.
func op(id, method, path, summary, tag string, status int, errs ...int) huma.Operation {
	return huma.Operation{
		OperationID: id, Method: method, Path: Prefix + path, Summary: summary, Tags: []string{tag},
		DefaultStatus: status, MaxBodyBytes: maxBodyBytes,
		Errors: append([]int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusInternalServerError}, errs...),
	}
}

func register(a huma.API, h *api.Handlers) {
	const (
		collection  = "/collections/{collection}"
		entry       = collection + "/entries/{id}"
		read, write = http.StatusOK, http.StatusCreated
	)
	huma.Register(a, op("listCollections", http.MethodGet, "/collections", "List collections", "Collections", read, 403), h.ListCollections)
	huma.Register(a, op("createCollection", http.MethodPost, "/collections", "Create a collection", "Collections", write, 403, 409, 413, 422), h.CreateCollection)
	huma.Register(a, op("getCollection", http.MethodGet, collection, "Get a collection and its current schema", "Collections", read, 404), h.GetCollection)
	huma.Register(a, op("updateCollection", http.MethodPatch, collection, "Update a collection's settings", "Collections", read, 403, 404, 413, 422), h.UpdateCollection)
	huma.Register(a, op("deleteCollection", http.MethodDelete, collection, "Delete an empty collection", "Collections", http.StatusNoContent, 403, 404, 409), h.DeleteCollection)
	huma.Register(a, op("reviseSchema", http.MethodPut, collection+"/schema", "Publish a new schema version", "Collections", read, 403, 404, 409, 413, 422), h.ReviseSchema)
	huma.Register(a, op("getThemeStyles", http.MethodGet, "/theme/styles", "Describe the theme's styles: breakpoints, tokens and the stylesheet", "Theme", read, 404), h.GetThemeStyles)
	huma.Register(a, op("listEntries", http.MethodGet, collection+"/entries", "List entries", "Entries", read, 404), h.ListEntries)
	huma.Register(a, op("createEntry", http.MethodPost, collection+"/entries", "Create a draft entry", "Entries", write, 403, 404, 409, 413, 422), h.CreateEntry)
	huma.Register(a, op("getEntry", http.MethodGet, entry, "Get an entry", "Entries", read, 404), h.GetEntry)
	huma.Register(a, op("updateEntry", http.MethodPut, entry, "Replace an entry's data", "Entries", read, 403, 404, 409, 413, 422), h.UpdateEntry)
	huma.Register(a, op("createEntryPreview", http.MethodPost, entry+"/preview", "Create a short-lived link that shows the entry's draft in the theme", "Entries", read, 404), h.CreateEntryPreview)
	huma.Register(a, op("deleteEntry", http.MethodDelete, entry, "Move an entry to the trash", "Entries", http.StatusNoContent, 403, 404, 409), h.DeleteEntry)
	huma.Register(a, op("reorderEntries", http.MethodPost, collection+"/reorder", "Place entries of a manual or tree collection in a given order", "Entries", http.StatusNoContent, 403, 404, 413, 422), h.ReorderEntries)
	registerWorkflow(a, h, entry)
	registerTranslations(a, h, entry)
	huma.Register(a, op("getMenu", http.MethodGet, "/menus/{menu}", "Get a published menu with its links resolved", "Menus", read, 404), h.GetMenu)
	registerModelling(a, h, collection)
	registerMedia(a, h)
	registerSEO(a, h)
	registerEmbeds(a, h)
	huma.Register(a, op("listPalette", http.MethodGet, "/palette/capabilities", "List what the command palette may run for the caller", "Palette", read, 404), h.ListPalette)
	huma.Register(a, op("runPalette", http.MethodPost, "/palette/run", "Run a capability from the command palette, with the caller's permissions", "Palette", read, 403, 404, 409, 413, 422), h.RunPalette)
	huma.Register(a, op("search", http.MethodGet, "/search", "Search the published entries", "Search", read, http.StatusTooManyRequests), h.Search)
}
