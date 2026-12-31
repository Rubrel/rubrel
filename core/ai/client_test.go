package ai

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/rubrel/rubrel/core/outbound"
)

// localSender allows what the operator's network would.
type localSender struct{ *fakeSender }

func (localSender) Check(raw string) (*url.URL, error) { return url.Parse(raw) }

const answerSchema = `{"$schema":"https://json-schema.org/draft/2020-12/schema","type":"object","additionalProperties":false,
	"required":["pattern"],"properties":{"pattern":{"type":"string","maxLength":10},"list":{"type":"array","maxItems":3,"items":{"anyOf":[{"type":"string","minLength":1}]}}}}`

func ask(t *testing.T, kind Kind, base string, status int, answer string, c Completion) (Answer, map[string]any, outbound.Request, error) {
	t.Helper()
	sender := &fakeSender{answer: outbound.Response{Status: status, Body: []byte(answer)}}
	c.Schema = json.RawMessage(answerSchema)
	got, err := newClient(Provider{Kind: kind, BaseURL: base}, Key{fakeKey}, sender).Complete(t.Context(), c)
	var body map[string]any
	if e := json.Unmarshal(sender.sent[0].Body, &body); e != nil {
		t.Fatal(e)
	}
	return got, body, sender.sent[0], err
}

func encoded(v any) string {
	raw, _ := json.Marshal(v)
	return string(raw)
}

// The schema on the wire keeps its shape without the limits, and a field named like a keyword stays.
const wireSchema = `{"additionalProperties":false,"properties":{"list":{"items":{"anyOf":[{"type":"string"}]},"type":"array"},"pattern":{"type":"string"}},"required":["pattern"],"type":"object"}`

var half = 0.5

var question = Completion{Model: "m", System: "Rules", Text: "Data", MaxTokens: 100}

func TestTheMessagesAPI(t *testing.T) {
	const answer = `{"model":"m-1","stop_reason":"end_turn","usage":{"input_tokens":10,"cache_read_input_tokens":5,"output_tokens":7},
		"content":[{"type":"thinking","thinking":"hm"},{"type":"text","text":"{\"pattern\":\"x\"}"}]}`
	got, body, req, err := ask(t, Anthropic, "https://a.example", 200, answer, question)
	if err != nil || string(got.JSON) != `{"pattern":"x"}` || got.Usage != (Usage{15, 7}) || got.Model != "m-1" {
		t.Fatalf("answer = %+v, %v", got, err)
	}
	if req.URL != "https://a.example/v1/messages" || req.Header.Get("X-Api-Key") != fakeKey || req.Header.Get("Anthropic-Version") == "" {
		t.Errorf("request to %s with %v", req.URL, req.Header)
	}
	want := `{"max_tokens":100,"messages":[{"content":[{"text":"Data","type":"text"}],"role":"user"}],"model":"m",` +
		`"output_config":{"format":{"schema":` + wireSchema + `,"type":"json_schema"}},"system":"Rules"}`
	if encoded(body) != want {
		t.Errorf("body = %s", encoded(body))
	}
	_, body, _, err = ask(t, Anthropic, "https://a.example", 200, `{"stop_reason":"refusal"}`,
		Completion{Image: &Image{Type: "image/png", Data: []byte("abc")}, Temperature: &half, Effort: "low"})
	if err == nil || body["temperature"] != 0.5 || body["output_config"].(map[string]any)["effort"] != "low" ||
		!strings.Contains(encoded(body["messages"]), `"source":{"data":"YWJj","media_type":"image/png","type":"base64"}`) {
		t.Errorf("an image: %v, %s", err, encoded(body))
	}
}

func TestTheChatCompletionsAPI(t *testing.T) {
	const answer = `{"model":"m-1","choices":[{"finish_reason":"stop","message":{"content":"{\"pattern\":\"x\"}"}}],"usage":{"prompt_tokens":10,"completion_tokens":7}}`
	got, body, req, err := ask(t, OpenAI, "https://a.example/v1", 200, answer, question)
	if err != nil || string(got.JSON) != `{"pattern":"x"}` || got.Usage != (Usage{10, 7}) {
		t.Fatalf("answer = %+v, %v", got, err)
	}
	if req.URL != "https://a.example/v1/chat/completions" || req.Header.Get("Authorization") != "Bearer "+fakeKey {
		t.Errorf("request to %s with %v", req.URL, req.Header)
	}
	want := `{"max_tokens":100,"messages":[{"content":"Rules","role":"system"},{"content":"Data","role":"user"}],"model":"m",` +
		`"response_format":{"json_schema":{"name":"answer","schema":` + wireSchema + `,"strict":true},"type":"json_schema"}}`
	if encoded(body) != want {
		t.Errorf("body = %s", encoded(body))
	}
	_, body, _, _ = ask(t, OpenAI, "https://api.openai.com/v1", 200, answer,
		Completion{Image: &Image{Type: "image/png", Data: []byte("abc")}, MaxTokens: 9, Temperature: &half, Effort: "low"})
	if body["max_completion_tokens"] != 9.0 || body["max_tokens"] != nil || body["reasoning_effort"] != "low" || body["temperature"] != 0.5 ||
		!strings.Contains(encoded(body["messages"]), `"url":"data:image/png;base64,YWJj"`) {
		t.Errorf("body = %s", encoded(body))
	}
}

// An answer that is not whole is an error, and what it cost is still told.
func TestUnfinishedAnswers(t *testing.T) {
	for name, c := range map[string]struct {
		kind         Kind
		answer, want string
	}{
		"messages, too long":  {Anthropic, `{"stop_reason":"max_tokens","usage":{"output_tokens":7}}`, "longer"},
		"chat, too long":      {OpenAI, `{"choices":[{"finish_reason":"length"}],"usage":{"completion_tokens":7}}`, "longer"},
		"chat, declined":      {OpenAI, `{"choices":[{"finish_reason":"stop","message":{"refusal":"no"}}],"usage":{"completion_tokens":7}}`, "declined"},
		"chat, nothing":       {OpenAI, `{"choices":[],"usage":{"completion_tokens":7}}`, "did not finish"},
		"messages, tool call": {Anthropic, `{"stop_reason":"tool_use","usage":{"output_tokens":7}}`, "did not finish"},
	} {
		got, _, _, err := ask(t, c.kind, "https://a.example", 200, c.answer, question)
		var failed *CallError
		if !errors.As(err, &failed) || failed.Retry || !strings.Contains(failed.Reason, c.want) || got.Usage.Output != 7 || got.JSON != nil {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
	for _, kind := range []Kind{Anthropic, OpenAI} {
		client := newClient(Provider{Kind: kind}, Key{}, &fakeSender{})
		if _, err := client.Complete(t.Context(), Completion{Schema: json.RawMessage(`{`)}); err == nil {
			t.Errorf("%s: a broken schema was sent", kind)
		}
	}
}

// What a provider says of a failure can quote the content or the key: only our words are kept.
func TestFailuresAreToldInOurWords(t *testing.T) {
	const leak = `{"error":{"message":"Invalid key ` + fakeKey + `"}}`
	for _, c := range []struct {
		status int
		header http.Header
		body   string
		reason string
		retry  bool
		after  time.Duration
	}{
		{400, nil, leak, "refused the request", false, 0},
		{401, nil, leak, "refused the API key", false, 0},
		{402, nil, leak, "billing", false, 0},
		{403, nil, leak, "may not", false, 0},
		{404, nil, leak, "neither this address", false, 0},
		{307, nil, leak, "another address", false, 0},
		{408, nil, leak, "refused the request", true, 0},
		{413, nil, leak, "too large", false, 0},
		{429, http.Header{"Retry-After": {"30"}}, leak, "slow down", true, 30 * time.Second},
		{429, http.Header{"Retry-After": {"86400"}}, leak, "slow down", true, maxWait},
		{429, nil, `{"error":{"details":{"error_code":"enforced_spend_limit_reached"}}}`, "spending limit", false, 0},
		{429, nil, `{"error":{"code":"insufficient_quota"}}`, "spending limit", false, 0},
		{500, http.Header{"X-Should-Retry": {"false"}}, leak, "overloaded", false, 0},
		{529, nil, leak, "overloaded", true, 0},
		{409, http.Header{"X-Should-Retry": {"true"}}, leak, "refused the request", true, 0},
	} {
		sender := &fakeSender{answer: outbound.Response{Status: c.status, Header: c.header, Body: []byte(c.body)}}
		_, err := newClient(claudeProvider, Key{fakeKey}, sender).Models(t.Context())
		var failed *CallError
		if !errors.As(err, &failed) {
			t.Fatalf("%d: %v", c.status, err)
		}
		if failed.Retry != c.retry || failed.After != c.after || failed.Unsure || !strings.Contains(err.Error(), c.reason) || strings.Contains(err.Error(), fakeKey) {
			t.Errorf("%d: %+v", c.status, failed)
		}
	}
}

var claudeProvider = Provider{Kind: Anthropic, BaseURL: "https://a.example"}

// After a request has left, the provider may have worked and will bill it: it is not sent twice.
func TestWhatIsNotRepeated(t *testing.T) {
	for name, c := range map[string]struct {
		err           error
		answer        outbound.Response
		retry, unsure bool
	}{
		"an internal address": {err: outbound.ErrBlocked},
		"a refused address":   {err: outbound.ErrPolicy},
		"no such name":        {err: &url.Error{Err: &net.DNSError{}}, retry: true},
		"no connection":       {err: &net.OpError{Op: "dial", Err: os.ErrDeadlineExceeded}, retry: true},
		"no answer in time":   {err: context.DeadlineExceeded, unsure: true},
		"a lost connection":   {err: &net.OpError{Op: "read", Err: os.ErrClosed}, unsure: true},
		"cancelled":           {err: context.Canceled, unsure: true},
		"a cut answer":        {answer: outbound.Response{Status: 200, Body: []byte("{}"), Truncated: true}, unsure: true},
		"not JSON":            {answer: outbound.Response{Status: 200, Body: []byte("<html>")}, unsure: true},
	} {
		_, err := newClient(claudeProvider, Key{fakeKey}, &fakeSender{err: c.err, answer: c.answer}).Models(t.Context())
		var failed *CallError
		if !errors.As(err, &failed) || failed.Retry != c.retry || failed.Unsure != c.unsure {
			t.Errorf("%s: %+v", name, failed)
		}
	}
	w := wire{sender: &fakeSender{}, header: http.Header{}}
	if err := w.call(t.Context(), http.MethodPost, "/", func() {}, nil); err == nil {
		t.Error("a body that does not encode was sent")
	}
}
