package ai

import (
	"context"
	"encoding/json"
	"net/http"
)

// anthropicVersion is the version of the Messages API this code was written against.
const anthropicVersion = "2026-10-21"

type anthropic struct{ wire }

func newAnthropic(w wire, key Key) Client {
	w.header.Set("Anthropic-Version", anthropicVersion)
	w.header.Set("X-Api-Key", key.value)
	return anthropic{w}
}

func (a anthropic) Models(ctx context.Context) ([]string, error) {
	return a.models(ctx, "/v1/models?limit=100")
}

// Complete implements Client.
func (a anthropic) Complete(ctx context.Context, c Completion) (Answer, error) {
	schema, err := forTheWire(c.Schema)
	if err != nil {
		return Answer{}, err
	}
	content := []any{}
	if c.Image != nil {
		content = append(content, map[string]any{"type": "image",
			"source": map[string]any{"type": "base64", "media_type": c.Image.Type, "data": c.Image.Data}})
	}
	if c.Text != "" {
		content = append(content, map[string]any{"type": "text", "text": c.Text})
	}
	output := map[string]any{"format": map[string]any{"type": "json_schema", "schema": schema}}
	if c.Effort != "" {
		output["effort"] = c.Effort
	}
	body := map[string]any{"model": c.Model, "max_tokens": c.MaxTokens, "system": c.System, "output_config": output,
		"messages": []any{map[string]any{"role": "user", "content": content}}}
	if c.Temperature != nil {
		body["temperature"] = *c.Temperature
	}
	var out struct {
		Model   string `json:"model"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		StopReason string `json:"stop_reason"`
		Usage      struct {
			Input       int `json:"input_tokens"`
			CacheWrites int `json:"cache_creation_input_tokens"`
			CacheReads  int `json:"cache_read_input_tokens"`
			Output      int `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := a.call(ctx, http.MethodPost, "/v1/messages", body, &out); err != nil {
		return Answer{}, err
	}
	answer := Answer{Model: out.Model, Usage: Usage{Input: out.Usage.Input + out.Usage.CacheWrites + out.Usage.CacheReads, Output: out.Usage.Output}}
	if out.StopReason != "end_turn" {
		return answer, unfinished(out.StopReason)
	}
	// What the model thought comes in blocks of their own; the answer is the text.
	for _, block := range out.Content {
		if block.Type == "text" {
			answer.JSON = append(answer.JSON, json.RawMessage(block.Text)...)
		}
	}
	return answer, nil
}
