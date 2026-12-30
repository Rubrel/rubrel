package api

import (
	"context"
	"encoding/json"
	"time"

	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/media"
	"github.com/rubrel/rubrel/core/model"
)

// Several media libraries with their metadata blueprint (F-MED-02), smart collections and
// near-duplicates (F-MED-05), ADR 0090.

// AssetLibrary is a media library.
type AssetLibrary struct {
	Handle string         `json:"handle"`
	Name   string         `json:"name"`
	Fields []model.Field  `json:"fields" doc:"Metadata blueprint: the fields its files carry."`
	Schema map[string]any `json:"schema,omitempty" doc:"JSON Schema compiled from the fields, which validates a file's data."`
}

func libraryOf(l media.Library) AssetLibrary {
	out := AssetLibrary{Handle: l.Handle, Name: l.Name, Fields: l.Fields}
	if out.Fields == nil {
		out.Fields = []model.Field{}
	}
	if len(l.Schema) > 0 {
		_ = json.Unmarshal(l.Schema, &out.Schema) // compiled by the service
	}
	return out
}

// ListAssetLibrariesOutput lists the media libraries.
type ListAssetLibrariesOutput struct {
	Body struct {
		Libraries []AssetLibrary `json:"libraries"`
		CanManage bool           `json:"can_manage" doc:"Whether the caller may create, change and delete libraries."`
	}
}

// ListAssetLibraries lists the media libraries.
func (h *Handlers) ListAssetLibraries(ctx context.Context, _ *struct{}) (*ListAssetLibrariesOutput, error) {
	if err := h.library(ctx, capability.Read); err != nil {
		return nil, err
	}
	all, err := h.media.Libraries(ctx)
	if err != nil {
		return nil, mediaProblem(ctx, err)
	}
	out := &ListAssetLibrariesOutput{}
	out.Body.CanManage = h.media.CanManageLibraries(ctx)
	out.Body.Libraries = make([]AssetLibrary, len(all))
	for i, l := range all {
		out.Body.Libraries[i] = libraryOf(l)
	}
	return out, nil
}

// AssetLibraryOutput returns one library.
type AssetLibraryOutput struct {
	Body AssetLibrary
}

// AssetLibraryBody is what a library is made of.
type AssetLibraryBody struct {
	Name   string        `json:"name" minLength:"1" maxLength:"100"`
	Fields []model.Field `json:"fields,omitempty"`
}

// CreateAssetLibraryInput creates a library.
type CreateAssetLibraryInput struct {
	Body struct {
		Handle string `json:"handle" minLength:"1" maxLength:"40" doc:"Lowercase slug, fixed once created."`
		AssetLibraryBody
	}
}

// manage runs a change of the libraries for a caller who may change content models.
func (h *Handlers) manage(ctx context.Context) error {
	if err := h.authorize(ctx, capability.Permission{Resource: "schema", Action: capability.Manage}); err != nil {
		return err
	}
	return h.library(ctx, capability.Read)
}

func answerLibrary(ctx context.Context, l media.Library, err error) (*AssetLibraryOutput, error) {
	if err != nil {
		return nil, mediaProblem(ctx, err)
	}
	return &AssetLibraryOutput{Body: libraryOf(l)}, nil
}

// CreateAssetLibrary adds a media library.
func (h *Handlers) CreateAssetLibrary(ctx context.Context, in *CreateAssetLibraryInput) (*AssetLibraryOutput, error) {
	if err := h.manage(ctx); err != nil {
		return nil, err
	}
	l, err := h.media.CreateLibrary(ctx, media.Library{Handle: in.Body.Handle, Name: in.Body.Name, Fields: in.Body.Fields})
	return answerLibrary(ctx, l, err)
}

// AssetLibraryPath names a library.
type AssetLibraryPath struct {
	Handle string `path:"handle" doc:"Library handle."`
}

// UpdateAssetLibraryInput replaces a library's name and blueprint.
type UpdateAssetLibraryInput struct {
	AssetLibraryPath
	Body AssetLibraryBody
}

// UpdateAssetLibrary renames a library or changes its blueprint.
func (h *Handlers) UpdateAssetLibrary(ctx context.Context, in *UpdateAssetLibraryInput) (*AssetLibraryOutput, error) {
	if err := h.manage(ctx); err != nil {
		return nil, err
	}
	l, err := h.media.UpdateLibrary(ctx, media.Library{Handle: in.Handle, Name: in.Body.Name, Fields: in.Body.Fields})
	return answerLibrary(ctx, l, err)
}

// DeleteAssetLibrary deletes an empty library.
func (h *Handlers) DeleteAssetLibrary(ctx context.Context, in *AssetLibraryPath) (*struct{}, error) {
	if err := h.manage(ctx); err != nil {
		return nil, err
	}
	if err := h.media.DeleteLibrary(ctx, in.Handle); err != nil {
		return nil, mediaProblem(ctx, err)
	}
	return nil, nil
}

// AssetFilter is what a smart collection looks for.
type AssetFilter struct {
	Search     string `json:"q,omitempty" maxLength:"200"`
	Kind       string `json:"kind,omitempty" enum:"image,file,video,audio,captions"`
	Library    string `json:"library,omitempty" maxLength:"100"`
	Expiring   bool   `json:"expiring,omitempty"`
	Duplicates bool   `json:"duplicates,omitempty"`
}

// AssetSearch is a smart collection.
type AssetSearch struct {
	ID        string      `json:"id"`
	Name      string      `json:"name"`
	Filter    AssetFilter `json:"filter"`
	CreatedAt time.Time   `json:"created_at"`
}

func searchOf(s media.SavedSearch) AssetSearch {
	return AssetSearch{ID: s.ID, Name: s.Name, Filter: AssetFilter(s.Filter), CreatedAt: s.CreatedAt}
}

// ListAssetSearchesOutput lists the smart collections.
type ListAssetSearchesOutput struct {
	Body struct {
		Searches []AssetSearch `json:"searches"`
	}
}

// ListAssetSearches lists the smart collections.
func (h *Handlers) ListAssetSearches(ctx context.Context, _ *struct{}) (*ListAssetSearchesOutput, error) {
	if err := h.library(ctx, capability.Read); err != nil {
		return nil, err
	}
	all, err := h.media.SavedSearches(ctx)
	if err != nil {
		return nil, mediaProblem(ctx, err)
	}
	out := &ListAssetSearchesOutput{}
	out.Body.Searches = make([]AssetSearch, len(all))
	for i, s := range all {
		out.Body.Searches[i] = searchOf(s)
	}
	return out, nil
}

// CreateAssetSearchInput saves a search.
type CreateAssetSearchInput struct {
	Body struct {
		Name   string      `json:"name" minLength:"1" maxLength:"100"`
		Filter AssetFilter `json:"filter"`
	}
}

// AssetSearchOutput returns one smart collection.
type AssetSearchOutput struct {
	Body AssetSearch
}

// CreateAssetSearch saves a search of the library under a name.
func (h *Handlers) CreateAssetSearch(ctx context.Context, in *CreateAssetSearchInput) (*AssetSearchOutput, error) {
	if err := h.library(ctx, capability.Update); err != nil {
		return nil, err
	}
	s, err := h.media.SaveSearch(ctx, in.Body.Name, media.Filter(in.Body.Filter))
	if err != nil {
		return nil, mediaProblem(ctx, err)
	}
	return &AssetSearchOutput{Body: searchOf(s)}, nil
}

// AssetSearchPath names a smart collection.
type AssetSearchPath struct {
	Search string `path:"search" doc:"Smart collection ID."`
}

// DeleteAssetSearch removes a smart collection.
func (h *Handlers) DeleteAssetSearch(ctx context.Context, in *AssetSearchPath) (*struct{}, error) {
	if err := h.library(ctx, capability.Update); err != nil {
		return nil, err
	}
	if err := h.media.DeleteSearch(ctx, in.Search); err != nil {
		return nil, mediaProblem(ctx, err)
	}
	return nil, nil
}

// SimilarAssetsOutput lists the images that look like one.
type SimilarAssetsOutput struct {
	Body struct {
		Assets []Asset `json:"assets"`
	}
}

// ListSimilarAssets lists the near-duplicates of an image (F-MED-05).
func (h *Handlers) ListSimilarAssets(ctx context.Context, in *AssetPath) (*SimilarAssetsOutput, error) {
	if err := h.library(ctx, capability.Read); err != nil {
		return nil, err
	}
	all, err := h.media.Similar(ctx, in.Asset)
	if err != nil {
		return nil, mediaProblem(ctx, err)
	}
	out := &SimilarAssetsOutput{}
	out.Body.Assets = make([]Asset, len(all))
	for i, a := range all {
		out.Body.Assets[i] = h.assetOf(a)
	}
	return out, nil
}
