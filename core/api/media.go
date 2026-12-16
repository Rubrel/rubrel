package api

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/media"
	"github.com/rubrel/rubrel/core/problem"
)

// The media library (F-MED-01, F-MED-03, F-MED-06, ADR 0049). Upload is the resumable tus endpoint
// (core/media/tus); these handlers list, describe, crop and delete what was uploaded. The service
// checks the permissions again on each file, own scope included.

// WithMedia turns the media library on. Without it, its routes answer 404.
func WithMedia(service *media.Service, delivery *media.Delivery) HandlerOption {
	return func(h *Handlers) { h.media, h.delivery = service, delivery }
}

// Asset is a file of the media library as the API returns it.
type Asset struct {
	ID       string `json:"id"`
	Filename string `json:"filename"`
	Library  string `json:"library,omitempty" doc:"Handle of the media library the file is in."`
	// Data is left out for a public read token: metadata is for the people who run the site.
	Data     map[string]any `json:"data,omitempty" doc:"Values of the library's metadata fields. Absent for public read tokens."`
	MIMEType string         `json:"mime_type" doc:"Sniffed from the content."`
	Size     int64          `json:"size"`
	Width    int            `json:"width,omitempty"`
	Height   int            `json:"height,omitempty"`
	Alt      string         `json:"alt,omitempty" doc:"Alternative text offered when the image is placed."`
	Credit   string         `json:"credit,omitempty"`
	License  string         `json:"license,omitempty"`
	// ExpiresOn is a day, as YYYY-MM-DD.
	ExpiresOn string `json:"expires_on,omitempty" format:"date"`
	Rights    string `json:"rights,omitempty" enum:"expiring,expired" doc:"Present when the right to use the file ends within 30 days, or has ended."`
	// FocalPoint and Crops are present on images.
	FocalPoint *FocalPoint     `json:"focal_point,omitempty"`
	Crops      map[string]Crop `json:"crops,omitempty"`
	Thumbnail  string          `json:"thumbnail_url,omitempty" doc:"Smallest rendition of an image."`
	Preview    string          `json:"preview_url,omitempty" doc:"Large rendition of a whole image."`
	Download   string          `json:"url,omitempty" doc:"Address of a file that is not an image."`
	Duplicates []string        `json:"duplicates,omitempty" doc:"IDs of other files of the library with exactly the same bytes, at most 10. The upload is never refused for it: choosing between them is an editor's call."`
	CreatedAt  time.Time       `json:"created_at"`
	UpdatedAt  time.Time       `json:"updated_at"`
}

// FocalPoint is a point of an image, from 0 (left, top) to 1 (right, bottom).
type FocalPoint struct {
	X float64 `json:"x" minimum:"0" maximum:"1"`
	Y float64 `json:"y" minimum:"0" maximum:"1"`
}

// Crop is a rectangle in pixels of the image, from its top-left corner.
type Crop struct {
	X      int `json:"x" minimum:"0"`
	Y      int `json:"y" minimum:"0"`
	Width  int `json:"width" minimum:"1"`
	Height int `json:"height" minimum:"1"`
}

func (h *Handlers) assetOf(a media.Asset) Asset {
	out := Asset{
		ID: a.ID, Filename: a.Filename, Library: a.Library, MIMEType: a.MIMEType, Size: a.Size, Width: a.Width, Height: a.Height,
		Alt: a.Alt, Credit: a.Credit, License: a.License, CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt,
		Duplicates: a.Duplicates,
	}
	if len(a.Data) > 0 {
		_ = json.Unmarshal(a.Data, &out.Data) // an object was checked against the blueprint
	}
	if a.ExpiresOn != nil {
		out.ExpiresOn = a.ExpiresOn.Format(time.DateOnly)
		switch left := time.Until(*a.ExpiresOn); {
		case left < 0:
			out.Rights = "expired"
		case left < media.ExpiryNotice:
			out.Rights = "expiring"
		}
	}
	if !a.IsImage() {
		out.Download = h.delivery.Download(a)
		return out
	}
	out.FocalPoint = &FocalPoint{X: a.FocalPoint.X, Y: a.FocalPoint.Y}
	if len(a.Crops) > 0 {
		out.Crops = map[string]Crop{}
	}
	for name, r := range a.Crops {
		out.Crops[name] = Crop(r)
	}
	out.Thumbnail, out.Preview = h.delivery.Thumbnail(a), h.delivery.Picture(a, "").Src
	return out
}

func assetPermission(action capability.Action) capability.Permission {
	return capability.Permission{Resource: "assets", Action: action}
}

// library checks that there is a media library and that the caller holds action on it.
func (h *Handlers) library(ctx context.Context, action capability.Action) error {
	if err := h.authorize(ctx, assetPermission(action)); err != nil {
		return err
	}
	if h.media == nil {
		return Problem(ctx, problem.New(problem.NotFound, "The media library is not configured on this server."))
	}
	return nil
}

// mediaCode maps an error of the media library to a code of the ADR 0011 catalog.
type mediaCode struct {
	err  error
	code string
}

var mediaCodes = []mediaCode{
	{media.ErrNotFound, problem.NotFound},
	{media.ErrForbidden, problem.Forbidden},
	{media.ErrInUse, problem.Conflict},
	{media.ErrTaken, problem.Conflict},
	{media.ErrKept, problem.Conflict},
	{media.ErrInvalid, problem.ValidationFailed},
}

func mediaProblem(ctx context.Context, err error) error {
	i := slices.IndexFunc(mediaCodes, func(m mediaCode) bool { return errors.Is(err, m.err) })
	if i < 0 {
		return Problem(ctx, err)
	}
	return Problem(ctx, problem.New(mediaCodes[i].code, err.Error()))
}

// AssetPath names a file of the library.
type AssetPath struct {
	Asset string `path:"asset" doc:"Asset ID."`
}

// AssetOutput returns one file.
type AssetOutput struct {
	Body Asset
}

func (h *Handlers) answer(ctx context.Context, a media.Asset, err error) (*AssetOutput, error) {
	if err != nil {
		return nil, mediaProblem(ctx, err)
	}
	out := &AssetOutput{Body: h.assetOf(a)}
	if p, ok := auth.PrincipalFrom(ctx); ok && p.PublishedOnly() {
		out.Body.Data = nil
	}
	return out, nil
}

// change runs a modification of a file for a caller who may update the library.
func (h *Handlers) change(ctx context.Context, modify func() (media.Asset, error)) (*AssetOutput, error) {
	if err := h.library(ctx, capability.Update); err != nil {
		return nil, err
	}
	a, err := modify()
	return h.answer(ctx, a, err)
}

// ListAssetsInput searches and pages the library.
type ListAssetsInput struct {
	Search     string `query:"q" doc:"Matches the file name, the alternative text and the credit."`
	Library    string `query:"library" doc:"Only the files of this library."`
	Kind       string `query:"kind" enum:"image,file" doc:"Images, or everything else."`
	Expiring   bool   `query:"expiring" doc:"Only files whose rights end within 30 days or have ended."`
	Duplicates bool   `query:"duplicates" doc:"Only files that another file of the library duplicates (same bytes)."`
	PageSize   int    `query:"page[size]" minimum:"1" maximum:"100"`
	After      string `query:"page[after]"`
}

// ListAssetsOutput is one page of the library, newest first.
type ListAssetsOutput struct {
	Body struct {
		Assets []Asset  `json:"assets"`
		Page   PageInfo `json:"page"`
	}
}

// ListAssets lists and searches the media library (F-MED-05).
func (h *Handlers) ListAssets(ctx context.Context, in *ListAssetsInput) (*ListAssetsOutput, error) {
	if err := h.library(ctx, capability.Read); err != nil {
		return nil, err
	}
	q := media.Query{Library: in.Library, Search: in.Search, Kind: in.Kind, After: in.After, Limit: in.PageSize, DuplicatesOnly: in.Duplicates}
	if in.Expiring {
		before := time.Now().Add(media.ExpiryNotice)
		q.ExpiringBefore = &before
	}
	page, err := h.media.Assets(ctx, q)
	if err != nil {
		return nil, mediaProblem(ctx, err)
	}
	out := &ListAssetsOutput{}
	out.Body.Assets = make([]Asset, len(page.Assets))
	for i, a := range page.Assets {
		out.Body.Assets[i] = h.assetOf(a)
	}
	out.Body.Page.Next = page.Next
	return out, nil
}

// GetAsset returns one file of the library.
func (h *Handlers) GetAsset(ctx context.Context, in *AssetPath) (*AssetOutput, error) {
	if err := h.library(ctx, capability.Read); err != nil {
		return nil, err
	}
	a, err := h.media.Asset(ctx, in.Asset)
	return h.answer(ctx, a, err)
}

// UpdateAssetInput changes a file's metadata: absent fields stay, empty ones are cleared.
type UpdateAssetInput struct {
	AssetPath
	Body struct {
		Alt       *string        `json:"alt,omitempty"`
		Credit    *string        `json:"credit,omitempty"`
		License   *string        `json:"license,omitempty"`
		ExpiresOn *string        `json:"expires_on,omitempty" doc:"YYYY-MM-DD, or empty for rights that do not end."`
		Library   *string        `json:"library,omitempty" doc:"Moves the file to this library."`
		Data      map[string]any `json:"data,omitempty" doc:"Replaces the values of the library's metadata fields, checked against its schema."`
	}
}

// UpdateAsset describes a file (F-MED-06).
func (h *Handlers) UpdateAsset(ctx context.Context, in *UpdateAssetInput) (*AssetOutput, error) {
	description := media.Description{Alt: in.Body.Alt, Credit: in.Body.Credit, License: in.Body.License, ExpiresOn: in.Body.ExpiresOn, Library: in.Body.Library}
	if in.Body.Data != nil {
		description.Data, _ = json.Marshal(in.Body.Data) // decoded from JSON just before
	}
	return h.change(ctx, func() (media.Asset, error) { return h.media.Describe(ctx, in.Asset, description) })
}

// FocalPointInput moves an image's focal point.
type FocalPointInput struct {
	AssetPath
	Body FocalPoint
}

// SetFocalPoint moves the point automatic crops keep in view (F-MED-03).
func (h *Handlers) SetFocalPoint(ctx context.Context, in *FocalPointInput) (*AssetOutput, error) {
	return h.change(ctx, func() (media.Asset, error) { return h.media.SetFocalPoint(ctx, in.Asset, media.FocalPoint(in.Body)) })
}

// CropPath names a crop of an image.
type CropPath struct {
	AssetPath
	Name string `path:"name" enum:"portrait,square,wide" doc:"The format the crop is used in."`
}

// SetCropInput draws a crop.
type SetCropInput struct {
	CropPath
	Body Crop
}

// SetCrop chooses what a format shows of an image (F-MED-03).
func (h *Handlers) SetCrop(ctx context.Context, in *SetCropInput) (*AssetOutput, error) {
	return h.change(ctx, func() (media.Asset, error) { return h.media.SetCrop(ctx, in.Asset, in.Name, media.Rect(in.Body)) })
}

// RemoveCrop goes back to the automatic crop around the focal point.
func (h *Handlers) RemoveCrop(ctx context.Context, in *CropPath) (*AssetOutput, error) {
	return h.change(ctx, func() (media.Asset, error) { return h.media.RemoveCrop(ctx, in.Asset, in.Name) })
}

// Usage is an entry that refers to a file.
type Usage struct {
	Collection string `json:"collection"`
	EntryID    string `json:"entry_id"`
	Slug       string `json:"slug"`
	Title      string `json:"title,omitempty"`
	Published  bool   `json:"published" doc:"The public sees the reference, or will at the scheduled time."`
}

// UsagesOutput lists where a file is used.
type UsagesOutput struct {
	Body struct {
		Usages []Usage `json:"usages"`
		Hidden int     `json:"hidden" doc:"Entries that use the file and that you may not read."`
	}
}

// ListUsages lists the entries that use a file (F-MED-06).
func (h *Handlers) ListUsages(ctx context.Context, in *AssetPath) (*UsagesOutput, error) {
	if err := h.library(ctx, capability.Read); err != nil {
		return nil, err
	}
	usages, hidden, err := h.media.Usages(ctx, in.Asset)
	if err != nil {
		return nil, mediaProblem(ctx, err)
	}
	out := &UsagesOutput{}
	out.Body.Usages = make([]Usage, len(usages))
	for i, u := range usages {
		out.Body.Usages[i] = Usage{Collection: u.Collection, EntryID: u.EntryID, Slug: u.Slug, Title: u.Title, Published: u.Published}
	}
	out.Body.Hidden = hidden
	return out, nil
}

// DeleteAssetInput deletes a file.
type DeleteAssetInput struct {
	AssetPath
	Force bool `query:"force" doc:"Delete even though entries use the file."`
}

// DeleteAsset deletes a file; one that entries use answers 409 unless forced.
func (h *Handlers) DeleteAsset(ctx context.Context, in *DeleteAssetInput) (*struct{}, error) {
	if err := h.library(ctx, capability.Delete); err != nil {
		return nil, err
	}
	remove := h.media.Delete
	if in.Force {
		remove = h.media.ForceDelete
	}
	if err := remove(ctx, in.Asset); err != nil {
		return nil, mediaProblem(ctx, err)
	}
	return nil, nil
}
