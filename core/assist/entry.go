package assist

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/rubrel/rubrel/core/ai"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/permission"
)

// entry is an entry, without the fields the person may not read.
type entry struct {
	s          *Service
	e          content.Entry
	restricted map[string]permission.FieldAccess
	// title is the entry's title, when its data has one that is a string.
	title    string
	hasTitle bool
	// fields is the data decoded, and slots its texts.
	fields map[string]any
	slots  []slot
	// terms are the fields that hold terms and that the person may change.
	terms []content.TermField
}

type summaryText struct {
	Summary string `json:"summary"`
}

type titleText struct {
	Title string `json:"title"`
}

func (s *Service) entrySubject(ctx context.Context, e content.Entry, restricted map[string]permission.FieldAccess) (subject, error) {
	shared, err := s.Entries.SharedFields(ctx, e)
	if err != nil {
		return nil, err
	}
	out := entry{s: s, e: e, restricted: restricted}
	if out.fields, out.slots, err = textsOf(e.Data, s.Markdown.Blocks, shared); err != nil {
		return nil, err
	}
	if out.terms, err = s.Entries.TermFields(ctx, e); err != nil {
		return nil, err
	}
	out.terms = slices.DeleteFunc(out.terms, func(f content.TermField) bool { _, locked := restricted[f.Key]; return locked })
	out.title, out.hasTitle = out.fields["title"].(string)
	return out, nil
}

func (e entry) open() bool { return len(e.restricted) == 0 }

func (e entry) tasks() []string {
	var out []string
	if _, locked := e.restricted[content.SEOField]; !locked {
		out = append(out, ai.EntrySummary)
	}
	if _, locked := e.restricted["title"]; !locked && e.hasTitle {
		out = append(out, ai.EntryTitle)
	}
	if len(openTo(e.terms)) > 0 {
		out = append(out, ai.EntryTerms)
	}
	// These replace texts all over the entry: they are for who may change all of it.
	if e.open() && len(e.slots) > 0 {
		out = append(out, ai.EntryProofreading)
		if e.e.Group != "" && e.e.Group != e.e.ID { // made from another entry, as a copy to translate
			out = append(out, ai.EntryTranslation)
		}
	}
	return out
}

func (e entry) current(task string) any {
	switch task {
	case ai.EntrySummary:
		return summaryText{content.SEOOf(e.e.Data).Description}
	case ai.EntryTitle:
		return titleText{e.title}
	case ai.EntryTerms:
		return held(e.terms)
	}
	return numbered(e.slots)
}

func (e entry) question(ctx context.Context, task string) (ai.Material, error) {
	about := map[string]any{"language": e.e.Locale}
	if task == ai.EntryTranslation || task == ai.EntryProofreading {
		about["texts"] = numbered(e.slots).Texts
	} else {
		text, err := e.s.Markdown.Fields(e.e.Data)
		if err != nil {
			return ai.Material{}, err
		}
		if strings.TrimSpace(text) == "" {
			return ai.Material{}, fmt.Errorf("%w: write something first", permission.ErrInvalid)
		}
		about["title"], about["text"] = e.title, text
	}
	if task == ai.EntryTerms {
		groups, err := e.offeredTerms(ctx)
		if err != nil {
			return ai.Material{}, err
		}
		if len(groups) == 0 {
			return ai.Material{}, fmt.Errorf("%w: there is no other term to choose from", permission.ErrInvalid)
		}
		about["groups"] = groups
	}
	data, err := json.Marshal(about)
	return ai.Material{Data: data}, err
}

// change is the entry's data with a suggestion, and the field it wrote when that is one a model generated.
func (e entry) change(ctx context.Context, g ai.Suggestion) (data json.RawMessage, wrote string, err error) {
	var next struct {
		summaryText
		titleText
		ai.Texts
		ai.Terms
	}
	if err := json.Unmarshal(g.After, &next); err != nil {
		return nil, "", err
	}
	switch g.Task {
	case ai.EntrySummary:
		data, err = content.WithSEODescription(e.e.Data, next.Summary)
		return data, content.SEOField + ".description", err
	case ai.EntryTitle:
		data, err = content.WithTitle(e.e.Data, next.Title)
		return data, "title", err
	}
	if g.Task == ai.EntryTerms {
		data, err = e.withTerms(ctx, next.Terms.Terms)
		return data, "", err
	}
	data, err = putTexts(e.fields, e.slots, next.Texts)
	return data, "", err
}

// apply writes the working copy at the revision just read, so that nothing saved meanwhile is lost.
func (e entry) apply(ctx context.Context, g ai.Suggestion) error {
	data, wrote, err := e.change(ctx, g)
	if err != nil {
		return err
	}
	if wrote != "" {
		mark := content.AIMark{On: wrote, At: time.Now().UTC().Truncate(time.Second), Model: g.Model, Suggestion: g.ID}
		if data, err = content.WithAIMark(data, mark); err != nil {
			return err
		}
	}
	_, err = e.s.Entries.UpdateEntryIf(ctx, content.Entry{Collection: e.e.Collection, ID: e.e.ID, Data: data, Suggestion: g.ID},
		content.Expect{Revision: e.e.Revision})
	return err
}
