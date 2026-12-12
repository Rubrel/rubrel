package api_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/problem"
	"github.com/rubrel/rubrel/core/server"
	"github.com/rubrel/rubrel/core/styles"
)

// Spec: ADR-0042 (docs/specs/Block-styles.md section 6): custom values and additional classes need
// the `styles.manage` permission, and what the theme refuses is a validation error for everyone.

// stylesGate allows every permission except styles.manage when manage is false.
type stylesGate struct{ manage bool }

func (g stylesGate) Authorize(_ context.Context, p capability.Permission) error {
	if p.Resource == "styles" && !g.manage {
		return errors.New("no")
	}
	return nil
}

func theme(t *testing.T) *styles.Config {
	t.Helper()
	const raw = `{"version": 1, "layout": {"content": "40rem", "wide": "70rem"},
		"tokens": {"spacing": {"space-4": "1rem"}, "color": {"ink": "#111"}},
		"custom": {"spacing": true, "maxLength": "10rem"}}`
	c, err := styles.Parse("styles.json", []byte(raw), map[string]styles.Supports{
		"group": {"spacing.padding.top": true, "className": true, "anchor": true},
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func page(attrs string) string {
	return `{"slug": "home", "data": {"body": {"type": "doc", "content": [{"type": "group", "attrs": ` + attrs + `}]}}}`
}

func TestStylesNeedTheirPermissionThroughTheAPI(t *testing.T) {
	const pages = `{"handle": "pages", "name": "Pages", "schema": {"type": "object", "properties": {"body": {"type": "object"}}}}`
	const path = "/api/v1/collections/pages/entries"
	preset := `{"id": "a", "style": {"spacing": {"padding": {"top": "space-4"}}}}`
	custom := `{"id": "a", "style": {"spacing": {"padding": {"top": "2rem"}}}}`

	// A site administrator holds the permission; a managing editor does not.
	admin := newServer(t, server.Config{Authorizer: stylesGate{manage: true}, Styles: theme(t)})
	if r := call(t, admin, http.MethodPost, "/api/v1/collections", pages); r.status != http.StatusCreated {
		t.Fatalf("collection = %d %v", r.status, r.body)
	}
	if r := call(t, admin, http.MethodPost, path, page(custom)); r.status != http.StatusCreated {
		t.Fatalf("a manager writes a custom value: %d %v", r.status, r.problem)
	}
	tooLong := call(t, admin, http.MethodPost, path, strings.Replace(page(`{"id": "b", "style": {"spacing": {"padding": {"top": "40rem"}}}}`), "home", "long", 1))
	invalid := expectProblem(t, tooLong, http.StatusUnprocessableEntity, problem.ValidationFailed)
	if pointers(invalid)["/data/content/0/style/spacing/padding/top"] != "style" && len(invalid.Errors) == 0 {
		t.Fatalf("problem %+v, want a style error with a pointer", invalid)
	}

	editor := newServer(t, server.Config{Authorizer: stylesGate{manage: false}, Styles: theme(t)})
	call(t, editor, http.MethodPost, "/api/v1/collections", pages)
	if r := call(t, editor, http.MethodPost, path, page(preset)); r.status != http.StatusCreated {
		t.Fatalf("a preset needs no permission: %d %v", r.status, r.problem)
	}
	denied := expectProblem(t, call(t, editor, http.MethodPost, path, strings.Replace(page(custom), "home", "other", 1)), http.StatusForbidden, problem.Forbidden)
	if len(denied.Errors) != 1 || !strings.HasSuffix(denied.Errors[0].Pointer, "/style/spacing/padding/top") {
		t.Fatalf("forbidden problem %+v, want the offending value named", denied)
	}
	expectProblem(t, call(t, editor, http.MethodPost, path, strings.Replace(page(`{"id": "c", "className": "promo"}`), "home", "third", 1)), http.StatusForbidden, problem.Forbidden)
}

func TestStylesAreNotCheckedWithoutATheme(t *testing.T) {
	h := newServer(t, server.Config{Authorizer: stylesGate{manage: false}})
	const pages = `{"handle": "pages", "name": "Pages", "schema": {"type": "object"}}`
	call(t, h, http.MethodPost, "/api/v1/collections", pages)
	if r := call(t, h, http.MethodPost, "/api/v1/collections/pages/entries", page(`{"id": "a", "className": "promo"}`)); r.status != http.StatusCreated {
		t.Fatalf("without a theme the attributes pass through: %d %v", r.status, r.problem)
	}
}
