// Package webhooks tells other systems that something happened to the content (F-API, Technical.md,
// "Signed webhooks"; ADR 0077): a receiver registers a URL and the events it wants, and every event
// becomes a signed request, retried with a growing delay, whose attempts are kept in a log.
//
// A webhook carries identifiers, never content: what a receiver may read of an entry is for it to ask
// the API with its own token, which applies the permissions and the field rules a payload could not.
// Every request goes out through core/outbound, which refuses internal addresses.
package webhooks

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rubrel/rubrel/core/permission"
)

// Event names what happened.
type Event string

// The events a webhook can ask for. entry.updated is every save of an entry, which an editor makes
// often: a receiver asks for it on purpose.
const (
	EntryCreated         Event = "entry.created"
	EntryUpdated         Event = "entry.updated"
	EntryPublished       Event = "entry.published"
	EntryUnpublished     Event = "entry.unpublished"
	EntryDeleted         Event = "entry.deleted"
	EntryReviewRequested Event = "entry.review_requested"
	EntryReviewReturned  Event = "entry.review_returned"
	MediaCreated         Event = "media.created"
	MediaUpdated         Event = "media.updated"
	MediaDeleted         Event = "media.deleted"
	// MediaRightsExpiring is sent once per file and expiry date, when the right to use it ends within
	// 30 days or has ended (F-MED-06).
	MediaRightsExpiring Event = "media.rights_expiring"
	// Ping is the test a person asks for; it is sent to one webhook, whatever it asked for.
	Ping Event = "webhook.ping"
)

// Events lists the events a webhook can ask for, in the order the admin shows them.
var Events = []Event{EntryCreated, EntryUpdated, EntryPublished, EntryUnpublished, EntryDeleted,
	EntryReviewRequested, EntryReviewReturned, MediaCreated, MediaUpdated, MediaDeleted, MediaRightsExpiring}

// Webhook is a receiver and what it wants to hear.
type Webhook struct {
	ID   string
	Name string
	// URL is where the requests go. It may hold a secret of the receiver's, so audit lines name its host only.
	URL         string
	Events      []Event
	Collections []string
	Enabled     bool
	// SecretPrefix tells the signing secrets of two webhooks apart; the secret itself is never read out again.
	SecretPrefix string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Input is what a person gives to make or change a webhook.
type Input struct {
	Name        string
	URL         string
	Events      []Event
	Collections []string
	Enabled     bool
}

// Delivery states.
const (
	Pending   = "pending"
	Delivered = "delivered"
	Failed    = "failed"
)

// Delivery is one event for one webhook, and what became of it.
type Delivery struct {
	ID            string
	WebhookID     string
	Event         Event
	Status        string
	Attempts      int
	NextAttemptAt time.Time
	// ResponseStatus is the receiver's last status, 0 when it did not answer.
	ResponseStatus int
	Duration       time.Duration
	// Error is why the last attempt failed, in a few words.
	Error       string
	CreatedAt   time.Time
	AttemptedAt time.Time
	DeliveredAt time.Time
}

// Notice is something that happened, before it is told to anyone.
type Notice struct {
	Event Event
	// Collection is the entry's, empty for the media library.
	Collection string
	// ID is the entry's or the asset's.
	ID, Slug, Locale string
}

// Errors of the service; they wrap the permission package's, which the admin routes already map.
var (
	// ErrUnavailable is a server that has no key to seal secrets with.
	ErrUnavailable = errors.New("webhooks are off: the server has no " + KeyEnv)
)

const (
	maxName        = 100
	maxURL         = 2048
	maxCollections = 50
)

var handlePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)

// refusal is an input the person must change. It says so in its own words, and is an
// permission.ErrInvalid to the routes, which answer it as a validation failure.
type refusal struct{ words string }

func (r refusal) Error() string { return r.words }

func (refusal) Unwrap() error { return permission.ErrInvalid }

func invalid(format string, args ...any) error { return refusal{fmt.Sprintf(format, args...)} }

// URLPolicy decides which URLs a webhook may have; *outbound.Client does.
type URLPolicy interface {
	Check(raw string) (*url.URL, error)
}

// check cleans and validates an input. The URL is checked by the caller's policy.
func (in Input) check(urls URLPolicy) (Input, error) {
	in.Name, in.URL = strings.TrimSpace(in.Name), strings.TrimSpace(in.URL)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > maxName {
		return in, invalid("the name must have 1 to %d characters", maxName)
	}
	if len(in.URL) > maxURL {
		return in, invalid("the URL is longer than %d characters", maxURL)
	}
	if _, err := urls.Check(in.URL); err != nil {
		return in, invalid("%v", err)
	}
	if len(in.Events) == 0 {
		return in, invalid("choose at least one event")
	}
	for i, e := range in.Events {
		if !slices.Contains(Events, e) {
			return in, invalid("%q is not an event", e)
		}
		if slices.Contains(in.Events[:i], e) {
			return in, invalid("the event %s is listed twice", e)
		}
	}
	if len(in.Collections) > maxCollections {
		return in, invalid("at most %d collections", maxCollections)
	}
	for i, c := range in.Collections {
		if !handlePattern.MatchString(c) || slices.Contains(in.Collections[:i], c) {
			return in, invalid("%q is not a collection handle, or is listed twice", c)
		}
	}
	return in, nil
}

// payload is the body of a request, without its delivery ID, which the store adds.
func payload(n Notice, at time.Time) []byte {
	data := map[string]string{}
	for key, value := range map[string]string{"collection": n.Collection, "id": n.ID, "slug": n.Slug, "locale": n.Locale} {
		if value != "" {
			data[key] = value
		}
	}
	body, _ := json.Marshal(map[string]any{"event": n.Event, "created_at": at.UTC().Format(time.RFC3339), "data": data}) // strings and maps always encode
	return body
}
