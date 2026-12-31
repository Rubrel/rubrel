// Package seo is what the public site says of itself to search engines and agents (F-SEO-01,
// F-SEO-02, ADR 0051): the site settings behind robots.txt and llms.txt, the redirects, and the
// public routes that are not pages of the theme (robots.txt, the sitemap, llms.txt).
package seo

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/rubrel/rubrel/core/audit"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/render"
	"github.com/rubrel/rubrel/core/validation"
)

var (
	// ErrInvalid reports settings or a redirect the service refuses.
	ErrInvalid = errors.New("invalid input")
	// ErrConflict reports a redirect that clashes with another one.
	ErrConflict = errors.New("conflict")
	// ErrNotFound reports a redirect that does not exist.
	ErrNotFound = errors.New("not found")
)

// Tag is on every cached page and file built from the settings.
const Tag = render.TagSite

//go:embed settings.schema.json
var settingsSchemaJSON []byte

var settingsSchema = func() *validation.Schema {
	s, err := validation.Compile(settingsSchemaJSON)
	if err != nil {
		panic(err)
	}
	return s
}()

// Signals are the Content Signals of robots.txt: "yes", "no", or "" for no preference.
type Signals struct {
	Search  string `json:"search"`
	AIInput string `json:"ai_input"`
	AITrain string `json:"ai_train"`
}

// Settings is what the site says of itself.
type Settings struct {
	Title       string  `json:"title"`
	Description string  `json:"description"`
	Details     string  `json:"details"`
	LLMsTxt     bool    `json:"llms_txt"`
	Signals     Signals `json:"content_signals"`
	// HideAIMarks stops the pages from telling what AI wrote in them (ADR 0099). Left out when false, so that
	// the answer of a site that did not choose is the one clients know.
	HideAIMarks bool `json:"hide_ai_marks,omitempty"`
}

// Defaults are the settings of a site that has not chosen: indexed by search engines, not used to
// train models, no preference on AI answers.
func Defaults() Settings {
	return Settings{LLMsTxt: true, Signals: Signals{Search: "yes", AITrain: "no"}}
}

// Service reads and writes the settings and the redirects. It does not check permissions: its
// callers do (core/api).
type Service struct {
	Store Store
	// OnChange is called after a change of settings has committed, to purge what showed them.
	OnChange func()
}

// languages are the site's.
func (s *Service) languages(ctx context.Context) (content.Locales, error) {
	l, err := s.Store.Locales(ctx)
	return l.OrSingle(), err
}

// Settings returns the stored settings over the defaults.
func (s *Service) Settings(ctx context.Context) (Settings, error) {
	raw, err := s.Store.Settings(ctx)
	if err != nil {
		return Settings{}, err
	}
	out := Defaults()
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &out); err != nil {
			return Settings{}, fmt.Errorf("read the stored settings: %w", err)
		}
	}
	return out, nil
}

// SaveSettings replaces the settings with raw, checked against their schema: what it leaves out
// returns to the default.
func (s *Service) SaveSettings(ctx context.Context, raw json.RawMessage) (Settings, error) {
	if err := settingsSchema.Validate(raw); err != nil {
		return Settings{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	out := Defaults()
	_ = json.Unmarshal(raw, &out)  // the schema accepted it, so it decodes
	stored, _ := json.Marshal(out) // a struct of strings and booleans always encodes
	event := audit.New(ctx, content.ActorOf(ctx), "seo.settings", "settings/seo")
	event.Detail = stored
	if err := s.Store.SaveSettings(ctx, stored, event); err != nil {
		return Settings{}, err
	}
	if s.OnChange != nil {
		s.OnChange()
	}
	return out, nil
}
