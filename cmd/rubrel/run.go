package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/rubrel/rubrel/core/adminui"
	"github.com/rubrel/rubrel/core/ai"
	"github.com/rubrel/rubrel/core/api"
	"github.com/rubrel/rubrel/core/api/humaapi"
	"github.com/rubrel/rubrel/core/assist"
	"github.com/rubrel/rubrel/core/auth"
	"github.com/rubrel/rubrel/core/auth/accounts"
	"github.com/rubrel/rubrel/core/auth/accountshttp"
	"github.com/rubrel/rubrel/core/auth/passkeys"
	"github.com/rubrel/rubrel/core/auth/passwords"
	authpg "github.com/rubrel/rubrel/core/auth/postgres"
	"github.com/rubrel/rubrel/core/auth/sso"
	"github.com/rubrel/rubrel/core/auth/totp"
	"github.com/rubrel/rubrel/core/botauth"
	"github.com/rubrel/rubrel/core/content"
	"github.com/rubrel/rubrel/core/content/postgres"
	"github.com/rubrel/rubrel/core/database"
	"github.com/rubrel/rubrel/core/embeds"
	"github.com/rubrel/rubrel/core/events"
	"github.com/rubrel/rubrel/core/extension"
	"github.com/rubrel/rubrel/core/extension/points"
	"github.com/rubrel/rubrel/core/foundation"
	"github.com/rubrel/rubrel/core/help"
	"github.com/rubrel/rubrel/core/outbound"
	"github.com/rubrel/rubrel/core/permission"
	"github.com/rubrel/rubrel/core/preview"
	"github.com/rubrel/rubrel/core/ratelimit"
	"github.com/rubrel/rubrel/core/render"
	"github.com/rubrel/rubrel/core/render/pagecache"
	"github.com/rubrel/rubrel/core/search"
	"github.com/rubrel/rubrel/core/seo"
	"github.com/rubrel/rubrel/core/server"
	"github.com/rubrel/rubrel/core/version"
	"github.com/rubrel/rubrel/core/webhooks"
	"github.com/rubrel/rubrel/core/wpimport"
)

// Configuration, from the environment only (Technical.md, "Secrets").
const (
	databaseURLEnv = "RUBREL_DATABASE_URL"
	addrEnv        = "RUBREL_HTTP_ADDR"
	cursorKeyEnv   = "RUBREL_CURSOR_KEY"
	// unauthenticatedEnv set to "allow" lets every request through without a token, for local
	// development. It is refused unless the server listens on a loopback address.
	unauthenticatedEnv = "RUBREL_API_UNAUTHENTICATED"
	defaultAddr        = "127.0.0.1:8080"
)

func serve(ctx context.Context, getenv func(string) string) (err error) {
	if err := checkConfig(getenv); err != nil {
		return fmt.Errorf("the configuration is not valid:\n%w", err)
	}
	limitMemory(getenv)
	addr := listenAddr(getenv)
	open, err := openAccess(getenv(unauthenticatedEnv), addr)
	if err != nil {
		return err
	}
	db, err := openDatabase(ctx, getenv)
	if err != nil {
		return err
	}
	defer db.Close()
	cursorKey := getenv(cursorKeyEnv)
	if cursorKey == "" {
		slog.Warn(cursorKeyEnv + " is not set: pagination cursors stop working when the server restarts")
	}
	cfg, closeSite, err := assemble(ctx, getenv, db, cursorKey, open)
	if err != nil {
		return err
	}
	defer closeSite()
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	life := &server.Lifecycle{}
	cfg.Lifecycle, cfg.AccessLog = life, getenv(accessLogEnv) != "off"
	drain, _ := durationEnv(getenv, drainDelayEnv, 0)
	timeout, _ := durationEnv(getenv, shutdownTimeoutEnv, 30*time.Second)
	keep, _, _ := readRetention(getenv) // checked with the configuration, above
	idle := newIdleMemory()
	cfg.Ticks, cfg.ShutdownTimeout = append(cfg.Ticks, publishing(cfg.Content), purging(db, keep), idle.tick()), timeout
	if cfg.Tracing, err = readTracing(getenv); err != nil {
		return errors.Join(err, listener.Close())
	}
	stopMetrics, err := startMetrics(ctx, getenv, &cfg, db)
	if err != nil {
		return errors.Join(err, listener.Close())
	}
	defer stopMetrics()
	app, err := server.Application(cfg)
	if err != nil {
		return errors.Join(err, listener.Close())
	}
	defer func() { err = errors.Join(err, app.Close()) }()
	slog.Info("serving the API", "address", listener.Addr().String(), "path", humaapi.Prefix, "version", version.String())
	return app.Run(ctx, func(ctx context.Context) error {
		return server.Serve(ctx, listener, idle.count(app), server.WithDrain(life, drain), server.WithShutdownTimeout(timeout))
	})
}

// publishing applies scheduled publications and unpublications as they come due (ADR 0044). Several
// instances may run it: what is due is applied once.
func publishing(service *content.Service) foundation.Tick {
	return foundation.Tick{Name: "publish-due", Every: content.SchedulerInterval, Immediately: true,
		Run: service.PublishDue}
}

// assemble wires everything the server serves: the API on its services, the theme's pages and the
// styles that both read, and the device preview. The returned function stops what the theme started.
func assemble(ctx context.Context, getenv func(string) string, db *database.Pool, cursorKey string, open bool) (server.Config, func(), error) {
	state, err := openSharing(ctx, getenv)
	if err != nil {
		return server.Config{}, nil, err
	}
	modules, err := newModules(ctx, db, siteModules())
	if err != nil {
		state.close()
		return server.Config{}, nil, err
	}
	cfg, closeAll, err := assembleOn(ctx, getenv, db, cursorKey, open, state, modules)
	if err != nil {
		state.close()
		return server.Config{}, nil, err
	}
	return cfg, func() {
		closeAll()
		state.close()
	}, nil
}

func assembleOn(ctx context.Context, getenv func(string) string, db *database.Pool, cursorKey string, open bool, state *sharing, modules installed) (server.Config, func(), error) {
	// Pages are cached by tag and purged once a write has committed (ADR 0012).
	cache := state.cache
	hooks, imports, models, err := newOutgoing(db, getenv)
	if err != nil {
		return server.Config{}, nil, err
	}
	// The search keeps recent answers for a short time; a change of content forgets them (ADR 0076).
	searching := &search.Service{DefaultLocale: content.DefaultLocale, Path: render.PathOf}
	cfg := serverConfig(db, cursorKey, open, content.WithOnChange(contentChanged(cache, searching, hooks.notifyContent, extension.Listeners(modules.host, events.ContentChanged)...)),
		content.WithOnLocales(localesChanged(cache, searching, extension.Listeners(modules.host, events.LocalesChanged)...)),
		content.WithPublicationGuard(guardPublication(modules.host)))
	cfg.Extensions = modules.host
	cfg.Ticks = append(modules.host.Ticks(), modules.admin.Refreshing())
	modules.admin.Changed = func() { cache.Purge(render.TagCollections, render.TagSite) } // pages may show what a module changed
	searching.Languages = cfg.Content.Locales
	pages, err := siteHandler(ctx, getenv, open, cfg.Content, cache)
	if err != nil {
		return server.Config{}, nil, err
	}
	cfg.Site, cfg.Checks, cfg.Theme = pages.handler, state.checks(pages.checks), pages.theme
	cfg.TrustedProxies = state.trusted
	cfg.PageCache, _ = cache.(interface{ Stats() pagecache.Stats })
	cfg.Admin = adminui.Handler(adminui.Files())
	closeSite := func() {
		if pages.close != nil {
			pages.close()
		}
	}
	bots, err := attachVisitors(&cfg, searching, db, getenv, pages, cache, state.limits)
	if err != nil {
		closeSite()
		return server.Config{}, nil, err
	}
	suggestions := newAssist(models, cfg.Content, pages)
	if err := attachSessions(&cfg, db, getenv, state.limits, append(editingRoutes(db, cfg.Content), webhooks.Routes(hooks.service), help.Routes(newHelp(db, cfg.Content, modules.help)), botauth.Routes(bots.service), wpimport.Routes(imports), extension.Routes(modules.admin), ai.Routes(models.Providers), ai.UseRoutes(models), assist.Routes(suggestions))...); err != nil {
		closeSite()
		return server.Config{}, nil, err
	}
	imports.Entries, imports.Sessions, imports.Redirects = cfg.Content, cfg.Sessions, redirectsOf{cfg.SEO}
	imports.PathOf = importPaths(cfg.Content)
	hooks.service.Sessions, modules.admin.Sessions, models.Providers.Sessions = cfg.Sessions, cfg.Sessions, cfg.Sessions
	cfg.Ticks = append(cfg.Ticks, aiTicks(models)...)
	attachStyles(&cfg, pages)
	attachPreview(&cfg, pages, getenv(previewKeyEnv))
	library, err := readMediaConfig(getenv)
	closeMedia := func() {}
	if err == nil {
		closeMedia, err = attachMedia(ctx, &cfg, library, db, cache)
	}
	if err == nil && cfg.Media != nil {
		cfg.Media.Service.OnAction(hooks.notifyAsset)
		imports.Library, modules.core.MediaRights.Library = cfg.Media.Service, cfg.Media.Service
		attachImages(suggestions, models, cfg.Media.Service)
	}
	if err == nil && library != nil {
		cfg.Admin = adminui.Handler(adminui.Files(), library.origins...)
		// Pages and previews share the builder: both show the files, and allow their origins.
		if pages.previewer != nil {
			pages.previewer.Builder.Media, pages.previewer.Builder.MediaOrigins = cfg.Media.PageSource(), library.origins
		}
	}
	if err == nil {
		err = errors.Join(attachCapabilities(&cfg, getenv, db, pages, open, state.limits), attachEmbeds(&cfg, db, pages, cache, getenv), imports.Open(ctx))
	}
	if err != nil {
		closeSite()
		return server.Config{}, nil, err
	}
	stopHooks, stopCounts := hooks.start(ctx), bots.service.Maintain(ctx, countsInterval)
	return cfg, func() {
		imports.Close()
		stopHooks()
		stopCounts()
		closeMedia()
		closeSite()
		modules.host.Close()
	}, nil
}

// searchRateEnv is how many searches a minute one client may make, by the API or by the page; "0" turns
// the limit off. Behind a reverse proxy every visitor comes from its address (see server.RateLimiter).
const (
	searchRateEnv     = "RUBREL_SEARCH_RATE"
	defaultSearchRate = 60
	searchBurst       = 20
)

// attachSearch turns on the site search (ADR 0076): the route of the API, and the page of a theme that
// has a "search" template. No provider of embeddings is wired: search is by words until a deployment
// adds one (F-IA-05).
func attachSearch(cfg *server.Config, service *search.Service, db *database.Pool, pages site, rate string, limits ratelimit.Store) error {
	perMinute, err := searchRate(rate)
	if err != nil {
		return err
	}
	service.Index, service.Scopes = points.SearchIndex.Resolve(cfg.Extensions, postgres.NewSearch(db)), cfg.Content
	cfg.Search = service
	cfg.SearchLimit = server.NewRateLimiter(perMinute, min(searchBurst, perMinute), limits)
	if pages.pages != nil {
		pages.pages.Search = service
	}
	return nil
}

// attachSEO adds what search engines and agents read (ADR 0051): the settings and redirect routes
// of the API, and on a site with a theme its redirects, robots.txt, sitemap and llms.txt.
func attachSEO(cfg *server.Config, db *database.Pool, pages site, cache pagecache.Store, blocked func(context.Context) ([]string, error)) {
	service := &seo.Service{Store: postgres.NewSEO(db), OnChange: func() { cache.Purge(seo.Tag) }}
	cfg.SEO = service
	cfg.HTTPS = strings.HasPrefix(pages.siteURL, "https://")
	if pages.pages == nil {
		return
	}
	pages.pages.Redirects = service
	pages.pages.Builder.EntryMeta = entryMeta(cfg.Extensions)
	pages.pages.Builder.Info = func(ctx context.Context) (render.SiteInfo, error) {
		settings, err := service.Settings(ctx)
		return render.SiteInfo{Title: settings.Title, Description: settings.Description, HideAI: settings.HideAIMarks}, err
	}
	public := &seo.Public{Service: service, Manifest: pages.manifest, SiteURL: pages.siteURL, Cache: cache, Blocked: blocked}
	cfg.Site = public.Routes(cfg.Site)
}

// attachEmbeds adds the videos hosted elsewhere (ADR 0102): the providers an administrator turns on, and
// what pages show of them. Their titles are read through the one guarded client.
func attachEmbeds(cfg *server.Config, db *database.Pool, pages site, cache pagecache.Store, getenv func(string) string) error {
	policy, err := outbound.PolicyFromEnv(getenv)
	if err != nil {
		return err
	}
	cfg.Embeds = &embeds.Service{Store: postgres.NewEmbeds(db), Fetch: outbound.New(outbound.Embeds(policy)), OnChange: func() { cache.Purge(render.TagEmbeds) }}
	if pages.pages != nil {
		pages.pages.Builder.Embeds = cfg.Embeds
	}
	return nil
}

// attachSessions turns on the admin's sign-in (ADR 0046): a personal API token opens a cookie session.
// Passkeys (ADR 0052) work at the one origin configured; without it they are off. Authenticator apps
// (ADR 0096) need the key their secrets are sealed under.
func attachSessions(cfg *server.Config, db *database.Pool, getenv func(string) string, limits ratelimit.Store, routes ...accountshttp.Extension) error {
	store := authpg.NewStore(db)
	roles := permission.NewService(store)
	tokens := auth.NewService(store, roles)
	cfg.Sessions = auth.NewSessions(tokens, store)
	cfg.Sessions.ShareLimits(limits)
	var keys *passkeys.Service
	passkeyOrigin := getenv(webauthnOriginEnv)
	if passkeyOrigin != "" {
		var err error
		if keys, err = passkeys.New(passkeyOrigin, store, cfg.Sessions); err != nil {
			return fmt.Errorf("%s: %w", webauthnOriginEnv, err)
		}
	}
	sealer, err := totpSealer(getenv)
	if err != nil {
		return err
	}
	if keys != nil || sealer != nil {
		cfg.Sessions.OfferSecondFactor()
	} else {
		slog.Warn("no second factor is asked of anyone: set " + totp.KeyEnv + " or " + webauthnOriginEnv)
	}
	provider, err := newSSO(getenv, store, cfg.Sessions)
	if err != nil {
		return err
	}
	codes := totp.New(store, cfg.Sessions, sealer, issuer(getenv))
	cfg.Accounts = accountshttp.New(accounts.NewService(accounts.Config{
		Store: store, Roles: store, Permissions: roles, Tokens: tokens, Issued: store, Sessions: cfg.Sessions,
	}), cfg.Sessions, append(routes, passkeys.Routes(keys), totp.Routes(codes), passwords.Routes(passwords.New(store, cfg.Sessions)), sso.Routes(provider))...)
	return nil
}

// totpSealer reads the key of the authenticator apps' secrets; nil without one.
func totpSealer(getenv func(string) string) (*totp.Sealer, error) {
	key := getenv(totp.KeyEnv)
	if key == "" {
		return nil, nil
	}
	return totp.NewSealer(key)
}

// issuer names the site in people's authenticator apps: the host they sign in at.
func issuer(getenv func(string) string) string {
	for _, name := range []string{webauthnOriginEnv, siteURLEnv} {
		if u, err := url.Parse(getenv(name)); err == nil && u.Hostname() != "" {
			return u.Hostname()
		}
	}
	return "Rubrel"
}

// attachStyles gives the API the theme's style configuration (ADR 0042): writes are checked against
// it, so the `styles.manage` guard acts on real content, and `resolve=styles` and /theme/styles answer
// with it. A theme without a style file leaves the guard off, as it has nothing to check against.
func attachStyles(cfg *server.Config, pages site) {
	if pages.styles != nil {
		cfg.Styles = pages.styles.Config
	}
}

// previewKeyEnv signs preview links. Unset, a random key is used and links stop working at restart,
// which a link that lives minutes survives.
const previewKeyEnv = "RUBREL_PREVIEW_KEY"

// webauthnOriginEnv is the public origin of the admin, such as https://cms.example.org, which passkeys
// are bound to.
const webauthnOriginEnv = "RUBREL_PASSKEY_ORIGIN"

// attachPreview turns on the device preview (ADR 0041): the token-only /preview/ pages of an engine
// theme, and the links that open them, or the headless theme's preview URL.
func attachPreview(cfg *server.Config, pages site, key string) {
	if pages.previewer == nil {
		return
	}
	signer := preview.NewSigner([]byte(key), 0)
	pages.previewer.Signer = signer
	cfg.Previews = previewLinks{pages.previewer}
	if pages.preview != nil {
		pages.preview.Signer, pages.preview.Entries = signer, cfg.Content
		cfg.Preview = pages.preview
	}
}

// previewLinks adapts the renderer's links to the API's.
type previewLinks struct{ p *render.Previewer }

func (l previewLinks) Link(ctx context.Context, e content.Entry) (api.PreviewLink, error) {
	link, err := l.p.Link(ctx, e)
	return api.PreviewLink{Token: link.Token, URL: link.URL, ExpiresAt: link.ExpiresAt}, err
}

// serverConfig wires the services on the database: API tokens (ADR 0013), or no check at all when the
// API is explicitly open for local development.
func serverConfig(db *database.Pool, cursorKey string, open bool, options ...content.Option) server.Config {
	options = append([]content.Option{content.WithCursorKey([]byte(cursorKey)), content.WithIndexSync()}, options...)
	cfg := server.Config{
		Content: content.NewService(postgres.NewRepository(db), options...),
	}
	// The indexes of indexed fields are built outside the migrations (ADR 0078): catch up at start.
	cfg.Content.BuildIndexes(context.Background())
	if open {
		cfg.Authorizer = api.AllowAll{}
		return cfg
	}
	store := authpg.NewStore(db)
	content.WithRefusalLog(store)(cfg.Content)
	cfg.Authenticate = server.Authentication(auth.NewService(store, permission.NewService(store)))
	cfg.Authorizer = server.Authorizer()
	return cfg
}

// openDatabase connects to PostgreSQL and brings its schema up to date.
func openDatabase(ctx context.Context, getenv func(string) string) (*database.Pool, error) {
	if getenv(databaseURLEnv) == "" {
		return nil, fmt.Errorf("%s is not set", databaseURLEnv)
	}
	db, err := postgres.Open(ctx, getenv(databaseURLEnv))
	if err != nil {
		return nil, err
	}
	if err := database.Migrate(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// openAccess tells whether the API is open to every request without a token: only when explicitly
// asked for, and only on a loopback address.
func openAccess(unauthenticated, addr string) (bool, error) {
	switch unauthenticated {
	case "":
		return false, nil
	case "allow":
		host, _, err := net.SplitHostPort(addr)
		if ip := net.ParseIP(host); err != nil || (host != "localhost" && (ip == nil || !ip.IsLoopback())) {
			return false, fmt.Errorf("%s=allow is only accepted on a loopback address, not %q", unauthenticatedEnv, addr)
		}
		slog.Warn("the API is open to every request without authentication (" + unauthenticatedEnv + "=allow)")
		return true, nil
	}
	return false, fmt.Errorf("%s must be empty or allow, not %q", unauthenticatedEnv, unauthenticated)
}
