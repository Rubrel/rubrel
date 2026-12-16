package main

import (
	"net/url"
	"strings"
	"time"

	"github.com/rubrel/rubrel/core/botauth"
	botauthpg "github.com/rubrel/rubrel/core/botauth/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/outbound"
	"github.com/rubrel/rubrel/core/ratelimit"
	"github.com/rubrel/rubrel/core/render/pagecache"
	"github.com/rubrel/rubrel/core/search"
	"github.com/rubrel/rubrel/core/seo"
	"github.com/rubrel/rubrel/core/server"
)

// countsInterval is how often the counts of agent visits are written; a test shortens it.
var countsInterval = 10 * time.Second

// directoryFetcher is how the key directories of agents are read: only through the guarded client of
// core/outbound (ADR 0077). A test replaces it, since a directory must be an https address.
var directoryFetcher = func(policy outbound.Policy) botauth.Fetcher { return outbound.New(outbound.KeyDirectories(policy)) }

// botParts is what the server needs of Web Bot Auth: the service the admin talks to, and the guard that
// stands in front of the public site.
type botParts struct {
	service *botauth.Service
	guard   *botauth.Guard
}

// newBotAuth wires agent traffic (ADR 0085). Without a public address (RUBREL_SITE_URL) signatures are
// not checked, since a signature is bound to the site's own address: visits are still counted, and the
// policies for a User-Agent token still apply.
func newBotAuth(db *database.Pool, getenv func(string) string, siteURL string, onChange func()) (botParts, error) {
	policy, err := outbound.PolicyFromEnv(getenv)
	if err != nil {
		return botParts{}, err
	}
	store := botauthpg.New(db)
	recorder := &botauth.Recorder{Sink: store}
	service := &botauth.Service{Store: store, Traffic: recorder, OnChange: onChange}
	guard := &botauth.Guard{Rules: service, Traffic: recorder}
	if u, err := url.Parse(siteURL); err == nil && u.Host != "" {
		guard.Scheme, guard.Authority = u.Scheme, strings.ToLower(u.Host)
		guard.Verifier = botauth.NewVerifier(botauth.NewDirectory(directoryFetcher(policy)))
		service.Checking = true
	}
	return botParts{service: service, guard: guard}, nil
}

// attachBotAuth wires agent traffic in front of the public site, and tells robots.txt which agents are
// blocked. The policy stands in front of the pages and of nothing else: not the API, the admin or the
// preview (ADR 0085).
func attachBotAuth(cfg *server.Config, db *database.Pool, getenv func(string) string, pages site, cache pagecache.Store) (botParts, error) {
	bots, err := newBotAuth(db, getenv, pages.siteURL, func() { cache.Purge(seo.Tag) })
	if err != nil {
		return bots, err
	}
	attachSEO(cfg, db, pages, cache, bots.service.Blocked)
	if cfg.Site != nil {
		cfg.Site = bots.guard.Wrap(cfg.Site)
	}
	return bots, nil
}

// attachVisitors wires what concerns who visits the public site: its agents, and its search.
func attachVisitors(cfg *server.Config, searching *search.Service, db *database.Pool, getenv func(string) string, pages site, cache pagecache.Store, limits ratelimit.Store) (botParts, error) {
	bots, err := attachBotAuth(cfg, db, getenv, pages, cache)
	if err != nil {
		return bots, err
	}
	return bots, attachSearch(cfg, searching, db, pages, getenv(searchRateEnv), limits)
}
