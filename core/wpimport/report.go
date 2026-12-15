package wpimport

import (
	"fmt"
	"slices"
)

// Outcomes of a line of the report.
const (
	// Skipped: not imported, and why.
	Skipped = "skipped"
	// Rework: imported, and something in it needs a person (a shortcode, a block, a field).
	Rework = "rework"
	// Changed: already imported by an earlier run, and changed at the source since; left as it is.
	Changed = "changed"
)

// maxLines bounds the lines of a report, which is stored with its run and read by the admin.
const maxLines = 500

// Count tallies what happened to one kind of thing. In a dry run, Imported is what would be imported.
type Count struct {
	// Read is how many the source holds.
	Read int `json:"read"`
	// Imported is how many were created.
	Imported int `json:"imported"`
	// Existing is how many an earlier run had already brought, and were left as they are.
	Existing int `json:"existing"`
	// Skipped is how many were not imported.
	Skipped int `json:"skipped"`
	// Rework is how many of the imported need a person.
	Rework int `json:"rework"`
}

// Line is one thing a person should know: why something was skipped, what to rework by hand.
type Line struct {
	Outcome string `json:"outcome"`
	// Kind is what it is: "item:page", "term:category", "media", "redirect", "field".
	Kind     string `json:"kind"`
	SourceID string `json:"source_id,omitempty"`
	Title    string `json:"title,omitempty"`
	Reason   string `json:"reason"`
}

// CollectionLine says where a kind of content goes.
type CollectionLine struct {
	// From is the post type or taxonomy: "page", "taxonomy:category".
	From   string `json:"from"`
	Handle string `json:"handle"`
	// Action is "existing", "created", "would create" or "missing".
	Action string `json:"action"`
}

// Report is what a run did, or in a dry run would do (F-IMP-02).
type Report struct {
	DryRun      bool              `json:"dry_run"`
	Counts      map[string]*Count `json:"counts"`
	Collections []CollectionLine  `json:"collections"`
	Lines       []Line            `json:"lines"`
	// Dropped is how many lines were left out because the report holds only the first ones.
	Dropped int `json:"dropped_lines"`
	// Flagged counts what stands in the content as a placeholder, by kind and name.
	Flagged map[string]int `json:"flagged"`
	// Authors are the names the source gave, kept as text: no account is made.
	Authors []string `json:"authors"`
	// Phase says where a run in progress is.
	Phase string `json:"phase"`
}

func newReport(dry bool) *Report {
	return &Report{DryRun: dry, Counts: map[string]*Count{}, Flagged: map[string]int{}, Collections: []CollectionLine{}, Lines: []Line{}, Authors: []string{}}
}

func (r *Report) count(kind string) *Count {
	c := r.Counts[kind]
	if c == nil {
		c = &Count{}
		r.Counts[kind] = c
	}
	return c
}

func (r *Report) line(l Line) {
	l.Reason = truncate(l.Reason, 300)
	l.Title = truncate(l.Title, 120)
	if len(r.Lines) >= maxLines {
		r.Dropped++
		return
	}
	r.Lines = append(r.Lines, l)
}

// skip records an item that was not imported.
func (r *Report) skip(kind, id, title, reason string) {
	r.count(kind).Skipped++
	r.line(Line{Outcome: Skipped, Kind: kind, SourceID: id, Title: title, Reason: reason})
}

// rework records what a person must do on something imported.
func (r *Report) rework(kind, id, title, reason string) {
	r.line(Line{Outcome: Rework, Kind: kind, SourceID: id, Title: title, Reason: reason})
}

func (r *Report) author(name string) {
	if name != "" && !slices.Contains(r.Authors, name) && len(r.Authors) < 200 {
		r.Authors = append(r.Authors, name)
	}
}

// Summary is the totals, for the audit log and a first line of the screen.
func (r *Report) Summary() map[string]int {
	out := map[string]int{}
	for _, c := range r.Counts {
		out["read"] += c.Read
		out["imported"] += c.Imported
		out["existing"] += c.Existing
		out["skipped"] += c.Skipped
		out["rework"] += c.Rework
	}
	return out
}

func (n Note) String() string { return n.Kind + ":" + n.Name }

// describe says in a sentence what a note asks of a person.
func (n Note) describe() string {
	switch n.Kind {
	case "shortcode":
		return fmt.Sprintf("the shortcode [%s] has no equivalent; it is kept as text or as a flagged block", n.Name)
	case "block":
		return fmt.Sprintf("the block %s has no equivalent; it is kept as a flagged block with its HTML", n.Name)
	case "html":
		return "custom HTML is kept as a flagged block, as code"
	case "embed":
		return fmt.Sprintf("an embedded %s stands as a link", n.Name)
	case "media":
		return fmt.Sprintf("the file %s was not imported", n.Name)
	case "script":
		return fmt.Sprintf("a <%s> element was removed", n.Name)
	}
	return n.Kind + " " + n.Name
}

// distinct lists the notes once each, in the order met.
func distinct(notes []Note) []Note {
	var out []Note
	for _, n := range notes {
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}
