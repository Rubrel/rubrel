package render

import (
	"strconv"
	"strings"
)

// PrefersMarkdown reads the Accept header values: Markdown is chosen when the client names
// text/markdown with a weight at least that of HTML. A browser's */* alone keeps HTML.
func PrefersMarkdown(accept []string) bool {
	weights := map[string]float64{}
	for _, value := range accept {
		for _, part := range strings.Split(value, ",") {
			media, q := mediaRange(part)
			if media != "" {
				weights[media] = max(weights[media], q)
			}
		}
	}
	md, ok := weights["text/markdown"]
	if !ok || md <= 0 {
		return false
	}
	// The most specific range that covers HTML gives its weight.
	for _, html := range []string{"text/html", "text/*", "*/*"} {
		if q, ok := weights[html]; ok {
			return md >= q
		}
	}
	return true
}

// mediaRange returns the lower-cased media range and its weight (1 when absent or unreadable).
func mediaRange(part string) (string, float64) {
	fields := strings.Split(part, ";")
	media := strings.ToLower(strings.TrimSpace(fields[0]))
	q := 1.0
	for _, param := range fields[1:] {
		name, value, _ := strings.Cut(strings.TrimSpace(param), "=")
		if strings.EqualFold(strings.TrimSpace(name), "q") {
			if f, err := strconv.ParseFloat(strings.TrimSpace(value), 64); err == nil && f >= 0 && f <= 1 {
				q = f
			}
		}
	}
	return media, q
}
