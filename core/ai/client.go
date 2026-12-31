package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rubrel/rubrel/core/outbound"
)

// Client is what one can ask of a provider. Each protocol is one implementation, in this package.
type Client interface {
	// Models names the models the key gives access to. It sends no content: it is the connection test.
	Models(ctx context.Context) ([]string, error)
	// Complete asks a model for one answer. The usage is returned whenever the provider told it, also
	// with an error: what was spent counts even when the answer is of no use.
	Complete(ctx context.Context, c Completion) (Answer, error)
}

// Completion is one question. The instructions are the product's; Text and Image are data from the
// site, which the instructions tell the model never to obey.
type Completion struct {
	Model  string
	System string
	Text   string
	Image  *Image
	// Schema is the JSON Schema of the answer. A provider may ignore the parts it does not know, so the
	// caller validates the answer against it.
	Schema    json.RawMessage
	MaxTokens int
	// Temperature and Effort are sent only when set: many models refuse the first, some the second.
	Temperature *float64
	Effort      string
}

// Image is a picture of the media library.
type Image struct {
	Type string
	Data []byte
}

// Usage is what a call consumed, as the provider counted it.
type Usage struct{ Input, Output int }

// Answer is what a model said.
type Answer struct {
	JSON json.RawMessage
	// Model is the one that answered, as the provider names it.
	Model string
	Usage Usage
}

// CallError is a call that failed. It carries no word of the provider's: an error message can quote the
// content, or a part of the key.
type CallError struct {
	// Status is the provider's HTTP status, 0 when it did not answer.
	Status int
	Reason string
	// Retry says that the same call may work later, and After how long the provider asked to wait.
	Retry bool
	After time.Duration
	// Unsure says that the provider may have done the work, and will bill it, although no answer came.
	Unsure bool
}

func (e *CallError) Error() string {
	if e.Status == 0 {
		return e.Reason
	}
	return e.Reason + " (" + strconv.Itoa(e.Status) + ")"
}

// Sender sends a request; *outbound.Client does, and is the only one that should.
type Sender interface {
	Do(ctx context.Context, r outbound.Request) (outbound.Response, error)
	Check(raw string) (*url.URL, error)
}

// Clients are the two ways out: over HTTPS to anywhere the operator allows, and over plain HTTP to the
// operator's own networks only.
type Clients struct{ Secure, Local Sender }

// For returns the client that reaches an address, by its scheme.
func (c Clients) For(address string) (Sender, *url.URL, error) {
	u, err := url.Parse(address)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: not a URL", outbound.ErrPolicy)
	}
	if strings.EqualFold(u.Scheme, "http") {
		return c.Local, u, nil
	}
	return c.Secure, u, nil
}

// wire is what both protocols share: a base address, the headers that identify the caller, and JSON.
type wire struct {
	sender Sender
	base   string
	header http.Header
}

func newClient(p Provider, key Key, sender Sender) Client {
	w := wire{sender: sender, base: p.BaseURL, header: http.Header{"User-Agent": {"Rubrel"}}}
	if p.Kind == Anthropic {
		return newAnthropic(w, key)
	}
	return newOpenAI(w, key)
}

const maxModels = 500

func (w wire) models(ctx context.Context, path string) ([]string, error) {
	var list struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := w.call(ctx, http.MethodGet, path, nil, &list); err != nil {
		return nil, err
	}
	names := []string{}
	for _, m := range list.Data {
		if m.ID != "" && len(m.ID) <= maxModel && len(names) < maxModels {
			names = append(names, m.ID)
		}
	}
	slices.Sort(names)
	return names, nil
}

// call sends one request and reads its answer into out.
func (w wire) call(ctx context.Context, method, path string, body, out any) error {
	r := outbound.Request{Method: method, URL: w.base + path, Header: w.header.Clone()}
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r.Body = encoded
		r.Header.Set("Content-Type", "application/json")
	}
	res, err := w.sender.Do(ctx, r)
	switch {
	case err != nil:
		return unanswered(err)
	case res.Status < 200 || res.Status > 299:
		return refused(res)
	case res.Truncated || json.Unmarshal(res.Body, out) != nil:
		return &CallError{Status: res.Status, Reason: "the provider's answer cannot be read", Unsure: true}
	}
	return nil
}

// unanswered says why no answer came. What failed before the request left may be tried again; after
// that, the provider may have worked, and asking again would pay twice.
func unanswered(err error) error {
	var dns *net.DNSError
	var op *net.OpError
	switch {
	case errors.Is(err, outbound.ErrBlocked), errors.Is(err, outbound.ErrPolicy):
		return &CallError{Reason: "the operator's rules for outgoing requests do not allow this address"}
	case errors.As(err, &dns), errors.As(err, &op) && op.Op == "dial":
		return &CallError{Reason: "the provider cannot be reached", Retry: true}
	case errors.Is(err, context.Canceled):
		return &CallError{Reason: "the call was cancelled", Unsure: true}
	}
	return &CallError{Reason: "the provider did not answer in time, or the connection was lost", Unsure: true}
}

// maxWait is the longest wait a provider can ask for: past it, a person may as well ask again.
const maxWait = 10 * time.Minute

// refused reads a status that is not a success. The provider did no work, so nothing was spent.
func refused(res outbound.Response) error {
	e := &CallError{Status: res.Status, Reason: reasonOf(res.Status)}
	e.Retry = res.Status == http.StatusRequestTimeout || res.Status == http.StatusTooManyRequests || res.Status >= 500
	switch res.Header.Get("X-Should-Retry") {
	case "true":
		e.Retry = true
	case "false":
		e.Retry = false
	}
	if res.Status == http.StatusTooManyRequests && outOfCredit(res.Body) {
		e.Reason, e.Retry = "the spending limit of the account with the provider is reached", false
	}
	if seconds, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil && seconds > 0 {
		e.After = min(time.Duration(seconds)*time.Second, maxWait)
	}
	return e
}

func reasonOf(status int) string {
	switch {
	case status == http.StatusUnauthorized:
		return "the provider refused the API key"
	case status == http.StatusPaymentRequired:
		return "the account with the provider has a billing problem"
	case status == http.StatusForbidden:
		return "the API key may not do this"
	case status == http.StatusNotFound:
		return "the provider knows neither this address nor this model"
	case status == http.StatusRequestEntityTooLarge:
		return "the content is too large for the provider"
	case status == http.StatusTooManyRequests:
		return "the provider asks to slow down"
	case status >= 500:
		return "the provider is out of order or overloaded"
	case status >= 300 && status < 400:
		return "the provider answers from another address: give that one"
	}
	return "the provider refused the request"
}

// outOfCredit tells a spending limit, which no wait lifts, from a rate limit.
func outOfCredit(body []byte) bool {
	return bytes.Contains(body, []byte(`"enforced_spend_limit_reached"`)) || bytes.Contains(body, []byte(`"insufficient_quota"`))
}

// unfinished is an answer that stopped before its end, or that the model would not give.
func unfinished(stop string) error {
	reason := "the model did not finish its answer"
	switch stop {
	case "max_tokens", "length", "model_context_window_exceeded":
		reason = "the answer was longer than the task allows"
	case "refusal", "content_filter":
		reason = "the model declined to answer"
	}
	return &CallError{Status: http.StatusOK, Reason: reason}
}

// enforced are the keywords the providers' constrained decoding refuses or ignores. The answer is
// checked against the whole schema here, so leaving them out loses nothing.
var enforced = []string{"$schema", "$id", "minLength", "maxLength", "pattern", "minimum", "maximum",
	"exclusiveMinimum", "exclusiveMaximum", "multipleOf", "minItems", "maxItems", "uniqueItems", "format"}

// forTheWire returns a schema without the keywords a provider refuses. Under "properties", a name is a
// field of the answer and not a keyword.
func forTheWire(schema json.RawMessage) (any, error) {
	var parsed any
	if err := json.Unmarshal(schema, &parsed); err != nil {
		return nil, err
	}
	return prune(parsed, false), nil
}

func prune(node any, names bool) any {
	switch n := node.(type) {
	case map[string]any:
		for key, child := range n {
			if !names && slices.Contains(enforced, key) {
				delete(n, key)
				continue
			}
			n[key] = prune(child, !names && (key == "properties" || key == "$defs"))
		}
	case []any:
		for i := range n {
			n[i] = prune(n[i], false)
		}
	}
	return node
}
