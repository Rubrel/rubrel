// Package problem is the error format of ADR 0011: RFC 9457 Problem Details with three extensions,
// code, request_id and errors, identical in the REST API and in MCP. It has no HTTP framework
// dependency, so every surface reports errors from the same catalog.
package problem

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/validation"
)

// TypeBase prefixes the type URL of every problem. The host stays a placeholder (the reserved
// .invalid top-level domain) until the documentation domain is chosen (ADR 0011, ADR 0035).
const TypeBase = "https://docs.rubrel.invalid/problems/"

// Codes are part of the v1 contract: never rename one.
const (
	InvalidQuery     = "invalid_query"
	MalformedRequest = "malformed_request"
	Unauthenticated  = "unauthenticated"
	Forbidden        = "forbidden"
	NotFound         = "not_found"
	Conflict         = "conflict"
	PayloadTooLarge  = "payload_too_large"
	ValidationFailed = "validation_failed"
	RateLimited      = "rate_limited"
	Internal         = "internal_error"
)

type entry struct {
	status int
	title  string
}

// catalog is the fixed set of ADR 0011: one status and one title per code.
var catalog = map[string]entry{
	InvalidQuery:     {http.StatusBadRequest, "Invalid query"},
	MalformedRequest: {http.StatusBadRequest, "Malformed request"},
	Unauthenticated:  {http.StatusUnauthorized, "Authentication required"},
	Forbidden:        {http.StatusForbidden, "Forbidden"},
	NotFound:         {http.StatusNotFound, "Not found"},
	Conflict:         {http.StatusConflict, "Conflict"},
	PayloadTooLarge:  {http.StatusRequestEntityTooLarge, "Payload too large"},
	ValidationFailed: {http.StatusUnprocessableEntity, "Validation failed"},
	RateLimited:      {http.StatusTooManyRequests, "Rate limited"},
	Internal:         {http.StatusInternalServerError, "Unexpected error"},
}

// byStatus gives the code of a status set by a third-party component (the HTTP framework); a status
// outside the ADR 0011 set becomes a malformed request.
var byStatus = map[int]string{
	http.StatusBadRequest:            MalformedRequest,
	http.StatusUnauthorized:          Unauthenticated,
	http.StatusForbidden:             Forbidden,
	http.StatusNotFound:              NotFound,
	http.StatusConflict:              Conflict,
	http.StatusRequestEntityTooLarge: PayloadTooLarge,
	http.StatusUnprocessableEntity:   ValidationFailed,
	http.StatusTooManyRequests:       RateLimited,
}

// Problem is an RFC 9457 problem with the ADR 0011 extensions.
type Problem struct {
	Type      string         `json:"type" doc:"URL of the documentation of this kind of problem."`
	Title     string         `json:"title" doc:"Short summary of this kind of problem; it never changes for a code."`
	Status    int            `json:"status" doc:"HTTP status code."`
	Detail    string         `json:"detail,omitempty" doc:"Explanation of this occurrence."`
	Instance  string         `json:"instance,omitempty" doc:"Path of the request that failed."`
	Code      string         `json:"code" doc:"Stable, machine-readable identifier of the problem, part of the v1 contract."`
	RequestID string         `json:"request_id,omitempty" doc:"Identifier of the request, as in the logs and the audit log."`
	Errors    []InvalidField `json:"errors,omitempty" doc:"One entry per invalid field or parameter."`
}

// InvalidField is one invalid field or parameter.
type InvalidField struct {
	Pointer string `json:"pointer" doc:"JSON Pointer (RFC 6901) to the invalid value, in the body or in the query parameters."`
	Code    string `json:"code" doc:"Stable identifier of the broken rule."`
	Detail  string `json:"detail" doc:"Explanation."`
}

// New returns the problem of a catalog code; an unknown code is an internal error.
func New(code, detail string) *Problem {
	e, ok := catalog[code]
	if !ok {
		code, e = Internal, catalog[Internal]
	}
	return &Problem{Type: TypeBase + strings.ReplaceAll(code, "_", "-"), Title: e.title, Status: e.status, Detail: detail, Code: code}
}

// ForStatus returns the problem for an HTTP status set outside our code, such as by the framework.
func ForStatus(status int, detail string) *Problem {
	code, ok := byStatus[status]
	if !ok {
		if status >= http.StatusInternalServerError {
			return New(Internal, "")
		}
		code = MalformedRequest
	}
	return New(code, detail)
}

// Error implements error.
func (p *Problem) Error() string {
	if p.Detail == "" {
		return p.Title
	}
	return p.Title + ": " + p.Detail
}

// GetStatus returns the HTTP status.
func (p *Problem) GetStatus() int { return p.Status }

// ContentType makes JSON responses application/problem+json (RFC 9457).
func (p *Problem) ContentType(ct string) string {
	if ct == "application/json" {
		return "application/problem+json"
	}
	return ct
}

// With adds field errors.
func (p *Problem) With(fields ...InvalidField) *Problem {
	p.Errors = append(p.Errors, fields...)
	return p
}

// From maps an error of the service layer to its problem. Anything unexpected becomes an internal
// error with no detail: errors never carry SQL, paths or stack traces to the client.
func From(err error) *Problem {
	var p *Problem
	var query *content.QueryError
	var invalid *validation.Error
	var fields *content.ForbiddenFieldsError
	var loss *content.DataLossError
	var referenced *content.ReferencedError
	switch {
	case errors.As(err, &p):
		return p
	case errors.As(err, &query):
		p = New(InvalidQuery, plural(len(query.Issues), "query parameter is", "query parameters are")+" invalid.")
		for _, issue := range query.Issues {
			p.Errors = append(p.Errors, InvalidField{Pointer: issue.Pointer, Code: issue.Code, Detail: issue.Detail})
		}
		return p
	case errors.As(err, &invalid):
		p = New(ValidationFailed, plural(len(invalid.Fields), "field is", "fields are")+" invalid.")
		for _, f := range invalid.Fields {
			p.Errors = append(p.Errors, InvalidField{Pointer: "/data" + f.Path, Code: f.Code, Detail: f.Message})
		}
		return p
	case errors.Is(err, validation.ErrInvalidSchema):
		return New(ValidationFailed, "The JSON Schema is invalid.").With(InvalidField{Pointer: "/schema", Code: "invalid_schema", Detail: err.Error()})
	case errors.Is(err, content.ErrInvalid):
		return New(ValidationFailed, after(err, content.ErrInvalid))
	case errors.As(err, &fields):
		p = New(Forbidden, "You may not write these fields.")
		for _, field := range fields.Fields {
			p.Errors = append(p.Errors, InvalidField{Pointer: "/data/" + field, Code: "forbidden", Detail: "this field is not writable"})
		}
		return p
	case errors.As(err, &referenced):
		return New(Conflict, "Other entries point to this one ("+strconv.Itoa(referenced.Count)+"): confirm the deletion.")
	case errors.As(err, &loss):
		return dataLoss(loss.Impact)
	case errors.Is(err, content.ErrForbidden):
		return New(Forbidden, "")
	case errors.Is(err, content.ErrNotFound):
		return New(NotFound, "")
	case errors.Is(err, content.ErrConflict):
		return New(Conflict, after(err, content.ErrConflict))
	}
	return New(Internal, "")
}

// dataLoss names the stored values a schema change would lose (F-CONT-09).
func dataLoss(impact content.Impact) *Problem {
	p := New(Conflict, "The change would lose data: "+plural(impact.Refused, "stored value does", "stored values do")+" not fit it.")
	for _, r := range impact.Problems {
		p.Errors = append(p.Errors, InvalidField{
			Pointer: "/entries/" + r.EntryID + "/data/" + r.Field, Code: r.Reason,
			Detail: r.Collection + "/" + r.Slug + " (" + r.Copy + "): " + r.Field + " " + r.Reason,
		})
	}
	return p
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// after returns what err says beyond its sentinel: "conflict: slug taken" gives "slug taken".
func after(err, sentinel error) string {
	return strings.TrimPrefix(strings.TrimPrefix(err.Error(), sentinel.Error()), ": ")
}
