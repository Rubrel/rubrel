package render

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/rubrel/rubrel/core/render/pagecache"
)

// rebuildBudget bounds a rebuild beyond the render deadline: view building (the database) comes first.
const rebuildBudget = 5 * time.Second

// maxCachedPath bounds the keys a visitor can make the cache hold.
const maxCachedPath = 512

// cacheable: only public pages of a live site are shared between visitors.
func (s *Site) cacheable(r *http.Request) bool {
	return s.Cache != nil && s.Mode == Public && len(r.URL.Path) <= maxCachedPath
}

// cacheKey follows ADR 0012: the theme and its version, with the version of its style configuration (a
// deployment never serves pages built by the previous one), the variant (HTML or Markdown), and the path, which carries the locale.
func (s *Site) cacheKey(r *http.Request, markdownRequest bool) string {
	variant := "html"
	if markdownRequest {
		variant = "md"
	}
	ref := s.Builder.Manifest.Ref()
	version := ref.Version
	if st := s.Builder.Styles; st != nil {
		// A new styles.json never serves pages resolved under the old one, whatever the manifest says.
		version += "+styles." + st.Version
	}
	return ref.Name + "@" + version + "|" + variant + "|" + r.URL.Path
}

// serveCached answers from the cache. A fresh page is served as is. A stale one (past its soft TTL) is
// served while one request rebuilds it, so a renderer that is down never takes a cached page with it.
// A miss is built by one request, and the others wait for it.
func (s *Site) serveCached(w http.ResponseWriter, r *http.Request, nonce string, markdownRequest bool) {
	key := s.cacheKey(r, markdownRequest)
	item, state := s.Cache.Get(key)
	switch state {
	case pagecache.Fresh:
		s.write(w, item, nonce, "hit")
		return
	case pagecache.Stale:
		go s.refresh(context.WithoutCancel(r.Context()), key, r.URL.Path, markdownRequest)
		s.write(w, item, nonce, "stale")
		return
	}
	item, err := s.Cache.Build(r.Context(), key, func(ctx context.Context) (pagecache.Item, error) {
		return s.rebuild(ctx, r.URL.Path, markdownRequest)
	})
	if err != nil {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		s.fail(w, r, err)
		return
	}
	s.write(w, item, nonce, "miss")
}

// rebuild builds a page for the cache, with the placeholder nonce, on a context of its own: the
// request that started it may leave, and the others still wait for the result.
func (s *Site) rebuild(ctx context.Context, path string, markdownRequest bool) (pagecache.Item, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.deadline()+rebuildBudget)
	defer cancel()
	item, err := s.build(ctx, path, s.placeholder(), markdownRequest)
	if err == nil && item.Status != http.StatusOK {
		item.Uncacheable = true // a 404 or a status the theme chose is not worth sharing
	}
	return item, err
}

// refresh rebuilds a stale page in the background. If it fails the stale copy stays, until its hard
// TTL. One refresh runs at a time, whatever the number of stale pages being read: the renderer's queue
// is for the visitors who have no copy to be served. A page passed over is refreshed by a later read.
func (s *Site) refresh(ctx context.Context, key, path string, markdownRequest bool) {
	if !s.refreshing.CompareAndSwap(false, true) {
		return
	}
	defer s.refreshing.Store(false)
	_, err := s.Cache.Build(ctx, key, func(ctx context.Context) (pagecache.Item, error) {
		return s.rebuild(ctx, path, markdownRequest)
	})
	if err != nil && !errors.Is(err, ErrUnavailable) && !errors.Is(err, ErrTimeout) {
		slog.Error("page refresh failed", "path", path, "error", err)
	}
}

func (s *Site) deadline() time.Duration {
	if s.Deadline > 0 {
		return s.Deadline
	}
	return DefaultDeadline
}
