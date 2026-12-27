package entrycapability

// Classifications (F-CONT-06, ADR 0082): a term is an entry, so it is listed, read and drafted with the
// tools of its collection. What a term adds is where it is used.

import (
	"context"

	"github.com/rubrel/rubrel/core/capability"
	"github.com/rubrel/rubrel/core/content"
)

type referrer struct {
	Collection string `json:"collection"`
	ID         string `json:"id"`
	Slug       string `json:"slug"`
	Title      string `json:"title,omitempty"`
	// Published is known of the entries that use a file only.
	Published *bool `json:"published,omitempty"`
}

type usageList struct {
	Entries []referrer `json:"entries"`
	Others  int        `json:"others"`
}

// usagesTool is declared on classifications only.
var usagesTool = tool{
	verb: "listUsages", action: capability.Read, input: getInput, output: usagesOutput,
	title:       "List what uses a term of %s",
	description: "List the entries, of any collection you may read, that point to a term of the %s classification.",
}

func (c *Catalog) usages(ctx context.Context, collection string, in idArguments) (usageList, error) {
	out := usageList{Entries: []referrer{}}
	if _, err := rulesFor(ctx, collection, capability.Read); err != nil {
		return out, err
	}
	// The service leaves out what the caller may not read, and titles hidden from them.
	usage, err := c.Content.UsedIn(ctx, collection, in.ID)
	if err != nil {
		return out, err
	}
	for _, e := range usage.Entries {
		out.Entries = append(out.Entries, referrerOf(e))
	}
	out.Others = usage.Others
	return out, nil
}

func referrerOf(e content.Referrer) referrer {
	return referrer{Collection: e.Collection, ID: e.ID, Slug: e.Slug, Title: e.Title}
}
