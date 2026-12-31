package ai

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
)

type openAI struct {
	wire
	// limit is the name of the property that caps the answer: OpenAI's own models refuse the old one,
	// and the servers that copied its API know no other.
	limit string
}

func newOpenAI(w wire, key Key) Client {
	if key.value != "" {
		w.header.Set("Authorization", "Bearer "+key.value)
	}
	limit := "max_tokens"
	if u, err := url.Parse(w.base); err == nil && u.Hostname() == "api.openai.com" {
		limit = "max_completion_tokens"
	}
	return openAI{w, limit}
}

func (o openAI) Models(ctx context.Context) ([]string, error) { return o.models(ctx, "/models") }

// Complete implements Client.
func (o openAI) Complete(ctx context.Context, c Completion) (Answer, error) {
	schema, err := forTheWire(c.Schema)
	if err != nil {
		return Answer{}, err
	}
	// Text alone is sent as a plain string, which every server reads.
	var content any = c.Text
	if c.Image != nil {
		address := "data:" + c.Image.Type + ";base64," + base64.StdEncoding.EncodeToString(c.Image.Data)
		content = []any{
			map[string]any{"type": "text", "text": c.Text},
			map[string]any{"type": "image_url", "image_url": map[string]string{"url": address}},
		}
	}
	body := map[string]any{"model": c.Model, o.limit: c.MaxTokens,
		"messages": []any{
			map[string]any{"role": "system", "content": c.System},
			map[string]any{"role": "user", "content": content},
		},
		"response_format": map[string]any{"type": "json_schema",
			"json_schema": map[string]any{"name": "answer", "strict": true, "schema": schema}}}
	if c.Temperature != nil {
		body["temperature"] = *c.Temperature
	}
	if c.Effort != "" {
		body["reasoning_effort"] = c.Effort
	}
	var out struct {
		Model   string `json:"model"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
				Refusal string `json:"refusal"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Usage struct {
			Input  int `json:"prompt_tokens"`
			Output int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := o.call(ctx, http.MethodPost, "/chat/completions", body, &out); err != nil {
		return Answer{}, err
	}
	answer := Answer{Model: out.Model, Usage: Usage(out.Usage)}
	switch {
	case len(out.Choices) == 0:
		return answer, unfinished("")
	case out.Choices[0].Message.Refusal != "":
		return answer, unfinished("refusal")
	case out.Choices[0].FinishReason != "stop":
		return answer, unfinished(out.Choices[0].FinishReason)
	}
	answer.JSON = json.RawMessage(out.Choices[0].Message.Content)
	return answer, nil
}
