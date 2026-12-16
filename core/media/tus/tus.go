// Package tus is the resumable upload endpoint of the media library (F-MED-01, ADR 0026). It wraps
// tusd, which stays behind this package: nothing else imports it.
//
// Uploads are written to a staging directory. When the last byte arrives, the file goes through
// media.Service.Ingest (size, type sniffed from content, dimensions) before the final response, so the
// client learns at once whether the asset was accepted, and the staging copy is removed either way.
//
// Every request is authorised (deny by default) and every upload is bound to the actor who created it:
// nobody else can resume, inspect or cancel it.
package tus

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"regexp"
	"strings"

	tusd "github.com/tus/tusd/v2/pkg/handler"

	"github.com/tus/tusd/v2/pkg/filelocker"
	"github.com/tus/tusd/v2/pkg/filestore"
	xslog "golang.org/x/exp/slog"

	"github.com/rubrel/rubrel/core/media"
)

// AssetHeader carries the ID of the created asset in the response to the request that completes an
// upload.
const AssetHeader = "Rubrel-Asset-Id"

// DuplicateHeader lists, comma-separated, the IDs of the files already in the library that have the
// bytes of the one just uploaded. The upload succeeds all the same.
const DuplicateHeader = "Rubrel-Duplicate-Of"

// LibraryKey is the upload metadata naming the library the file goes to; absent, the default one.
const LibraryKey = "library"

// ErrForbidden is what an Authorize function returns to refuse a request.
var ErrForbidden = errors.New("forbidden")

// Config configures the upload endpoint.
type Config struct {
	// Path is the URL path the handler is mounted at, such as "/admin/uploads/". The handler strips it
	// and uses it to build upload URLs (the Location header).
	Path string
	// StagingDir holds unfinished uploads. It must exist and be private to the application.
	StagingDir string
	// Authorize decides whether the request may upload to the media library (the "assets.create"
	// permission, ADR 0013) and returns the actor it acts for. It is required: there is no default
	// that lets requests through.
	Authorize func(r *http.Request) (actor string, err error)
}

// idPattern is the shape of tusd's upload IDs (16 random bytes in hex). Anything else never reaches
// the store.
var idPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

type actorKey struct{}

type handler struct {
	svc       *media.Service
	store     filestore.FileStore
	tus       http.Handler
	authorize func(r *http.Request) (string, error)
}

// NewHandler returns the tus endpoint storing finished uploads through svc. Downloads, deferred
// lengths and upload concatenation are disabled; CORS is left to the application (same origin).
func NewHandler(cfg Config, svc *media.Service) (http.Handler, error) {
	if cfg.Authorize == nil {
		return nil, errors.New("tus: Config.Authorize is required")
	}
	if !strings.HasPrefix(cfg.Path, "/") || !strings.HasSuffix(cfg.Path, "/") {
		return nil, fmt.Errorf("tus: Config.Path %q must start and end with a slash", cfg.Path)
	}
	if info, err := os.Stat(cfg.StagingDir); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("tus: staging directory %q is not a directory", cfg.StagingDir)
	}
	h := &handler{svc: svc, store: filestore.New(cfg.StagingDir), authorize: cfg.Authorize}
	h.store.DirModePerm, h.store.FileModePerm = 0o750, 0o600
	composer := tusd.NewStoreComposer()
	composer.UseCore(h.store)
	composer.UseTerminater(h.store)
	filelocker.New(cfg.StagingDir).UseIn(composer)
	tus, err := tusd.NewHandler(tusd.Config{
		BasePath:        cfg.Path,
		StoreComposer:   composer,
		MaxSize:         svc.Limits().MaxSize,
		DisableDownload: true,
		Cors:            &tusd.CorsConfig{Disable: true},
		// Behind a TLS proxy, the upload's address must keep the scheme the browser used.
		RespectForwardedHeaders: true,
		// tusd's request logs carry upload metadata such as filenames (personal data): they are dropped,
		// and the hooks log what matters through log/slog.
		Logger:                    xslog.New(xslog.NewTextHandler(io.Discard, nil)),
		PreUploadCreateCallback:   h.beforeCreate,
		PreFinishResponseCallback: h.beforeFinish,
	})
	if err != nil {
		return nil, err
	}
	h.tus = tus
	return http.StripPrefix(strings.TrimSuffix(cfg.Path, "/"), h), nil
}

// ServeHTTP authorises the request and checks that the upload it targets belongs to the same actor,
// before tusd sees it.
func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	actor, err := h.authorize(r)
	if err != nil || actor == "" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if id := strings.Trim(r.URL.Path, "/"); id != "" && !h.owns(r.Context(), id, actor) {
		// Not found rather than forbidden: an upload ID reveals nothing about other people's uploads.
		http.NotFound(w, r)
		return
	}
	h.tus.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), actorKey{}, actor)))
}

func (h *handler) owns(ctx context.Context, id, actor string) bool {
	if !idPattern.MatchString(id) {
		return false
	}
	upload, err := h.store.GetUpload(ctx, id)
	if err != nil {
		return false
	}
	info, err := upload.GetInfo(ctx)
	return err == nil && info.MetaData["owner"] == actor
}

// beforeCreate refuses early what Ingest would refuse anyway, when the client announces it, and keeps
// only the metadata the server trusts: the sanitised filename and the owner.
func (h *handler) beforeCreate(ev tusd.HookEvent) (tusd.HTTPResponse, tusd.FileInfoChanges, error) {
	actor, _ := ev.Context.Value(actorKey{}).(string)
	if t := ev.Upload.MetaData["filetype"]; t != "" && !h.svc.Limits().Allows(t) {
		return tusd.HTTPResponse{}, tusd.FileInfoChanges{}, tusd.NewError("ERR_UNSUPPORTED_TYPE", "this file type is not accepted", http.StatusUnsupportedMediaType)
	}
	meta := tusd.MetaData{"filename": media.SanitizeFilename(ev.Upload.MetaData["filename"]), "owner": actor}
	if library := ev.Upload.MetaData[LibraryKey]; library != "" {
		if err := h.svc.HasLibrary(ev.Context, library); errors.Is(err, media.ErrInvalid) {
			return tusd.HTTPResponse{}, tusd.FileInfoChanges{}, tusd.NewError("ERR_UNKNOWN_LIBRARY", "there is no such library", http.StatusUnprocessableEntity)
		} else if err != nil {
			return tusd.HTTPResponse{}, tusd.FileInfoChanges{}, refusal(ev.Context, err)
		}
		meta[LibraryKey] = library
	}
	return tusd.HTTPResponse{}, tusd.FileInfoChanges{MetaData: meta}, nil
}

// beforeFinish ingests the finished upload, then removes the staging copy whatever the outcome.
func (h *handler) beforeFinish(ev tusd.HookEvent) (tusd.HTTPResponse, error) {
	ctx, id := ev.Context, ev.Upload.ID
	defer h.discard(ctx, id)
	asset, err := h.svc.Ingest(ctx, media.Upload{
		Filename:   ev.Upload.MetaData["filename"],
		Size:       ev.Upload.Size,
		UploadedBy: ev.Upload.MetaData["owner"],
		Library:    ev.Upload.MetaData[LibraryKey],
		Open: func(ctx context.Context) (io.ReadCloser, error) {
			upload, err := h.store.GetUpload(ctx, id)
			if err != nil {
				return nil, err
			}
			return upload.GetReader(ctx)
		},
	})
	if err != nil {
		return tusd.HTTPResponse{}, refusal(ctx, err)
	}
	header := tusd.HTTPHeader{AssetHeader: asset.ID}
	if len(asset.Duplicates) > 0 {
		header[DuplicateHeader] = strings.Join(asset.Duplicates, ",")
	}
	return tusd.HTTPResponse{Header: header}, nil
}

func (h *handler) discard(ctx context.Context, id string) {
	upload, err := h.store.GetUpload(ctx, id)
	if err == nil {
		err = h.store.AsTerminatableUpload(upload).Terminate(ctx)
	}
	if err != nil {
		slog.WarnContext(ctx, "media upload: staging copy not removed", "upload", id, "error", err)
	}
}

// refusal turns an Ingest error into the response the client sees. The messages are fixed: the
// error itself can name server paths, so it only goes to the log.
func refusal(ctx context.Context, err error) error {
	slog.InfoContext(ctx, "media upload: refused", "error", err)
	switch {
	case errors.Is(err, media.ErrTooLarge):
		return tusd.NewError("ERR_TOO_LARGE", "the file is over the size or pixel limit", http.StatusRequestEntityTooLarge)
	case errors.Is(err, media.ErrUnsupportedType):
		return tusd.NewError("ERR_UNSUPPORTED_TYPE", "this file type is not accepted", http.StatusUnsupportedMediaType)
	case errors.Is(err, media.ErrInvalid):
		return tusd.NewError("ERR_INVALID_FILE", "the file is empty, truncated or unreadable", http.StatusUnprocessableEntity)
	}
	return tusd.NewError("ERR_INTERNAL", "the file could not be stored", http.StatusInternalServerError)
}
