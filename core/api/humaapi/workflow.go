package humaapi

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/rubrel/rubrel/core/api"
)

// registerWorkflow registers the publication workflow (F-EDIT-03) and the revisions (F-EDIT-04) of
// an entry.
func registerWorkflow(a huma.API, h *api.Handlers, entry string) {
	const tag, read = "Publishing", http.StatusOK
	step := func(id, method, path, summary string) huma.Operation {
		return op(id, method, entry+path, summary, tag, read, 403, 404, 409, 413, 422)
	}
	huma.Register(a, step("submitEntry", http.MethodPost, "/submit", "Send an entry to review"), h.SubmitEntry)
	huma.Register(a, step("returnEntry", http.MethodPost, "/return", "Return an entry in review to draft"), h.ReturnEntry)
	huma.Register(a, step("publishEntry", http.MethodPost, "/publish", "Put an entry online now"), h.PublishEntry)
	huma.Register(a, step("scheduleEntry", http.MethodPost, "/schedule", "Put an entry online later"), h.ScheduleEntry)
	huma.Register(a, step("unpublishEntry", http.MethodPost, "/unpublish", "Take an entry offline, now or later"), h.UnpublishEntry)
	huma.Register(a, step("cancelEntrySchedule", http.MethodDelete, "/schedule", "Cancel the planned publication and unpublishing"), h.CancelEntrySchedule)
	huma.Register(a, step("archiveEntry", http.MethodPost, "/archive", "Archive an entry"), h.ArchiveEntry)
	huma.Register(a, step("unarchiveEntry", http.MethodPost, "/unarchive", "Make an archived entry a draft again"), h.UnarchiveEntry)

	const revisions, revision = "Revisions", "/revisions/{revision}"
	huma.Register(a, op("listEntryRevisions", http.MethodGet, entry+"/revisions", "List an entry's revisions, newest first", revisions, read, 404), h.ListRevisions)
	huma.Register(a, op("getEntryRevision", http.MethodGet, entry+revision, "Get a revision", revisions, read, 404), h.GetRevision)
	huma.Register(a, op("compareEntryRevision", http.MethodGet, entry+revision+"/diff", "Compare a revision with another version", revisions, read, 404), h.CompareRevision)
	huma.Register(a, op("restoreEntryRevision", http.MethodPost, entry+revision+"/restore", "Make a revision the working copy again", revisions, read, 403, 404, 409, 422), h.RestoreRevision)
	huma.Register(a, op("autosaveEntry", http.MethodPut, entry+"/autosave", "Keep unsaved work without changing the entry", revisions, read, 403, 404, 413, 422), h.AutosaveEntry)
}
