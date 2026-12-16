package problem

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/validation"
)

// Errors of the service layer map to the fixed ADR 0011 catalog, and never leak their cause.

func TestErrorsMapToTheCatalog(t *testing.T) {
	queryErr := &content.QueryError{Issues: []content.QueryIssue{{Pointer: "/sort/0", Code: content.CodeNotSortable, Detail: "d"}}}
	fieldsErr := fmt.Errorf("%w: %w", content.ErrInvalid, &validation.Error{Fields: []validation.FieldError{
		{Path: "/title", Code: "required", Message: "title is required"}, {Path: "/views", Code: "type", Message: "m"},
	}})
	cases := map[string]struct {
		err            error
		status         int
		code, detail   string
		pointer, field string
	}{
		"query":        {queryErr, 400, InvalidQuery, "1 query parameter is invalid.", "/sort/0", content.CodeNotSortable},
		"data":         {fieldsErr, 422, ValidationFailed, "2 fields are invalid.", "/data/title", "required"},
		"schema":       {fmt.Errorf("%w: %w: bad", content.ErrInvalid, validation.ErrInvalidSchema), 422, ValidationFailed, "The JSON Schema is invalid.", "/schema", "invalid_schema"},
		"invalid":      {fmt.Errorf("%w: slug must be a slug", content.ErrInvalid), 422, ValidationFailed, "slug must be a slug", "", ""},
		"not found":    {fmt.Errorf("x: %w", content.ErrNotFound), 404, NotFound, "", "", ""},
		"conflict":     {fmt.Errorf("%w: still has entries", content.ErrConflict), 409, Conflict, "still has entries", "", ""},
		"fields":       {&content.ForbiddenFieldsError{Fields: []string{"rank"}}, 403, Forbidden, "You may not write these fields.", "/data/rank", "forbidden"},
		"bare":         {content.ErrConflict, 409, Conflict, "", "", ""},
		"problem":      {fmt.Errorf("wrapped: %w", New(Forbidden, "no")), 403, Forbidden, "no", "", ""},
		"unexpected":   {errors.New("pq: password=secret"), 500, Internal, "", "", ""},
		"unknown code": {New("nope", "x"), 500, Internal, "x", "", ""},
	}
	for name, tc := range cases {
		p := From(tc.err)
		if p.Status != tc.status || p.Code != tc.code || p.Detail != tc.detail || p.Title == "" || p.Type != TypeBase+strings.ReplaceAll(tc.code, "_", "-") {
			t.Errorf("%s: From() = %+v, want %d %s %q", name, p, tc.status, tc.code, tc.detail)
		}
		if tc.pointer != "" && (len(p.Errors) == 0 || p.Errors[0].Pointer != tc.pointer || p.Errors[0].Code != tc.field) {
			t.Errorf("%s: errors = %+v, want %s at %s", name, p.Errors, tc.field, tc.pointer)
		}
	}
}

func TestStatusesFromTheFrameworkStayInTheCatalog(t *testing.T) {
	cases := map[int]string{
		http.StatusBadRequest: MalformedRequest, http.StatusUnprocessableEntity: ValidationFailed,
		http.StatusRequestEntityTooLarge: PayloadTooLarge, http.StatusNotAcceptable: MalformedRequest,
		http.StatusBadGateway: Internal, http.StatusTooManyRequests: RateLimited,
	}
	for status, code := range cases {
		if p := ForStatus(status, "d"); p.Code != code {
			t.Errorf("ForStatus(%d) = %s, want %s", status, p.Code, code)
		}
	}
	if p := ForStatus(http.StatusBadGateway, "secret"); p.Detail != "" {
		t.Errorf("ForStatus(502) detail = %q, want none", p.Detail)
	}
}

func TestProblemIsAnHTTPError(t *testing.T) {
	p := New(NotFound, "")
	if p.Error() != "Not found" || p.GetStatus() != 404 || p.ContentType("application/json") != "application/problem+json" || p.ContentType("text/plain") != "text/plain" {
		t.Fatalf("problem methods are wrong: %q %d", p.Error(), p.GetStatus())
	}
	if New(Conflict, "taken").Error() != "Conflict: taken" {
		t.Fatal("Error() should carry the detail")
	}
}

// F-CONT-09: a refused schema change names the values it would lose.
func TestADataLossIsAConflictNamingTheValues(t *testing.T) {
	p := From(&content.DataLossError{Impact: content.Impact{Refused: 2, Problems: []content.Refusal{
		{Collection: "talks", EntryID: "e1", Slug: "go", Copy: content.PublishedCopy, Field: "summary", Reason: "removed"}}}})
	if p.Code != Conflict || len(p.Errors) != 1 || p.Errors[0].Pointer != "/entries/e1/data/summary" || !strings.Contains(p.Detail, "2 stored values") {
		t.Fatalf("From() = %+v", p)
	}
}
