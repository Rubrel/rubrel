package fixtures

import (
	"context"
	"net/http"
)

func ssrfFixtures(ctx context.Context, target string) {
	// ruleid: go-ssrf
	http.Get(target)
	// ruleid: go-ssrf
	http.NewRequestWithContext(ctx, http.MethodGet, "https://"+target, nil)
	// ok: go-ssrf
	http.Get("https://proxy.golang.org/")
	// ok: go-ssrf
	http.NewRequest(http.MethodGet, "https://example.org/health", nil)
}
