package humaapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"

	"github.com/rubrel/rubrel/core/api"
	"github.com/rubrel/rubrel/core/problem"
)

// Errors that Huma writes itself follow the ADR 0011 problem format, and the OpenAPI document is
// generated, served and committed (ADR 0005).

func send(t *testing.T, method, target, body string) problem.Problem {
	t.Helper()
	mux := http.NewServeMux()
	Mount(mux, api.NewHandlers(nil, nil)) // the requests below never reach a handler
	rec := httptest.NewRecorder()
	api.WithRequestID(mux).ServeHTTP(rec, httptest.NewRequest(method, target, strings.NewReader(body)))
	var p problem.Problem
	if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" || json.Unmarshal(rec.Body.Bytes(), &p) != nil || p.Status != rec.Code {
		t.Fatalf("%s %s = %d %s %s, want a problem", method, target, rec.Code, ct, rec.Body)
	}
	if p.RequestID == "" || p.Instance != strings.Split(target, "?")[0] {
		t.Fatalf("problem %+v, want the request ID and path", p)
	}
	return p
}

func TestHumaErrorsAreProblems(t *testing.T) {
	entries := Prefix + "/collections/articles/entries"
	cases := map[string]struct {
		method, target, body string
		status               int
		code, pointer        string
	}{
		"malformed JSON":     {http.MethodPost, entries, `{"slug": `, 400, problem.MalformedRequest, ""},
		"unknown property":   {http.MethodPost, entries, `{"data": {}, "extra": 1}`, 422, problem.ValidationFailed, "/extra"},
		"missing data":       {http.MethodPost, entries, `{"slug": "x"}`, 422, problem.ValidationFailed, ""},
		"body too large":     {http.MethodPost, entries, `{"data": "` + strings.Repeat("x", maxBodyBytes) + `"}`, 413, problem.PayloadTooLarge, ""},
		"page size not int":  {http.MethodGet, entries + "?page%5Bsize%5D=many", "", 400, problem.InvalidQuery, "/page[size]"},
		"unknown parameter":  {http.MethodGet, entries + "?pagesize=3", "", 400, problem.InvalidQuery, "/pagesize"},
		"based_on not a int": {http.MethodPut, Prefix + "/collections/articles/schema", `{"based_on": "1", "schema": {}}`, 422, problem.ValidationFailed, "/based_on"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			p := send(t, tc.method, tc.target, tc.body)
			if p.Status != tc.status || p.Code != tc.code {
				t.Fatalf("problem %+v, want %d %s", p, tc.status, tc.code)
			}
			if tc.pointer != "" && (len(p.Errors) == 0 || p.Errors[0].Pointer != tc.pointer) {
				t.Fatalf("errors %+v, want one at %s", p.Errors, tc.pointer)
			}
		})
	}
}

// An error that is not a problem reaches Huma as a 500: its cause is logged, never sent.
func TestUnexpectedErrorsSayNothing(t *testing.T) {
	useProblemsForErrors()
	err := huma.NewError(http.StatusInternalServerError, "db password leaked", errors.New("pq: secret"))
	if p := err.(*problem.Problem); p.Code != problem.Internal || strings.Contains(p.Error(), "secret") || strings.Contains(p.Error(), "password") {
		t.Fatalf("NewError(500) = %+v, want an internal error without detail", p)
	}
	fields, onlyParameters := fieldsOf([]error{errors.New("plain"), &huma.ErrorDetail{Location: "body.a/b.c", Message: "m"}})
	if onlyParameters || fields[0].Pointer != "" || fields[1].Pointer != "/a~1b/c" {
		t.Fatalf("fieldsOf() = %+v, %v", fields, onlyParameters)
	}
}

// The committed api/openapi.json is the generated document (make generate rewrites it).
func TestOpenAPIIsCommittedAndServed(t *testing.T) {
	doc, err := OpenAPI()
	if err != nil {
		t.Fatal(err)
	}
	committed, err := os.ReadFile("../../../api/openapi.json")
	if err != nil || !bytes.Equal(doc, committed) {
		t.Fatalf("api/openapi.json is out of date (%v): run make generate", err)
	}
	mux := http.NewServeMux()
	Mount(mux, api.NewHandlers(nil, nil))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, Prefix+"/openapi.json", nil))
	var served struct {
		OpenAPI string         `json:"openapi"`
		Paths   map[string]any `json:"paths"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &served) != nil || served.OpenAPI != "3.1.0" || len(served.Paths) != 40 {
		t.Fatalf("GET openapi.json = %d %+v, want the OpenAPI 3.1 document with 40 paths", rec.Code, served)
	}
}
