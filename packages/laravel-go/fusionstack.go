// Package fusionstack is Fusion Stack for Laravel Go: the same API format as the
// fusion-stack/laravel PHP package, so @fusion-stack/client works unchanged against either
// backend.
//
// List the package in bootstrap/app.go, which renders every error as a JSON:API error document and
// gives every request an ID, and add it as middleware to your API routes, which resolves the
// Api-Version header:
//
//	stack := fusionstack.New(func(cfg *fusionstack.Config) {
//		cfg.Versioning = &fusionstack.Versioning{Latest: "2026-11-30"}
//	})
//
//	laravel.Options{
//		Packages: []laravel.Package{stack},
//		Routes: laravel.Routes{
//			APIPrefix: "/v1",
//			API: func(route *routing.Router, _ *config.Config) {
//				route.Middleware(stack).Group(func(route *routing.Router) {
//					route.Get("/orders", orders.Index)
//				})
//			},
//		},
//	}
package fusionstack

import (
	"bytes"
	"cmp"
	"context"
	"io"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/web"

	"github.com/fusion-stack/laravel-go/document"
)

// Config is Fusion Stack's settings, mirroring config/api.php in the PHP package.
type Config struct {
	// RequestIDs sends X-Request-Id on every response and meta.request_id in every error. On by
	// default.
	RequestIDs bool
	// ErrorPaths are the paths whose errors render as JSON:API error documents, such as v1/*.
	// * matches anything, the default.
	ErrorPaths []string
	// Versioning turns on date-based versioning. Off by default.
	Versioning *Versioning
	// Resources are the JSON:API resource types, for queries, includes and the OpenAPI document.
	Resources []*Resource
	// PageSize is the page size when a request sets none (api.query.page_size, 25), and
	// MaxPageSize the largest a request may ask for (api.query.max_page_size, 100).
	PageSize, MaxPageSize int
	// MaxIncludeDepth is how deep include paths may nest (api.query.max_include_depth, 3).
	MaxIncludeDepth int
	// HTTPCache sets the Cache-Control, ETag and Vary of GET responses.
	HTTPCache HTTPCache
	// ResponseCache keeps the responses of routes with CacheResponse.
	ResponseCache ResponseCache
	// Auth resolves each request's API client (api.auth.enabled). On by default.
	Auth bool
	// ClientResolver is your own authentication, tried before the API keys.
	ClientResolver ClientResolver
	// APIKeys looks up Authorization: Bearer fs_live_… and fs_test_… keys in the api_keys table,
	// and adds its migration. On by default; turn it off in an application without a database.
	APIKeys bool
	// TestKeysInProduction accepts fs_test_ keys when APP_ENV is production. Off by default.
	TestKeysInProduction bool
	// Idempotency runs requests with an Idempotency-Key once.
	Idempotency Idempotency
	// RateLimit limits each client's requests by its tier.
	RateLimit RateLimit
	// Webhooks sends events to the endpoints that subscribe to them.
	Webhooks Webhooks
	// TrackUsage records which versions each client uses, a row a day in api_version_usage
	// (api.versions.track_usage), and adds its migration. On by default; it needs a database.
	TrackUsage bool
}

func (c *Config) resource(kind string) *Resource {
	for _, resource := range c.Resources {
		if resource.kind == kind {
			return resource
		}
	}

	return nil
}

// FusionStack is the package to list in laravel.Options.Packages, and the middleware for API
// routes.
type FusionStack struct {
	config   Config
	registry *registry
	// production is whether APP_ENV is production, where test keys are turned away.
	production bool
}

// New returns the package with the default settings, changed by each configure function.
func New(configure ...func(cfg *Config)) *FusionStack {
	cfg := Config{
		RequestIDs: true, ErrorPaths: []string{"*"}, PageSize: 25, MaxPageSize: 100, MaxIncludeDepth: 3,
		HTTPCache:     HTTPCache{ETags: true, CacheControl: "private, no-cache", Vary: []string{VersionHeader, "Authorization", "Accept"}},
		ResponseCache: ResponseCache{Enabled: true},
		Auth:          true,
		APIKeys:       true,
		TrackUsage:    true,
		Webhooks: Webhooks{
			Enabled: true, Timeout: 10 * time.Second, DisableAfter: 5,
			Backoff: []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute, time.Hour, 3 * time.Hour, 6 * time.Hour, 12 * time.Hour},
		},
		Idempotency: Idempotency{
			Enabled: true, Methods: []string{http.MethodPost, http.MethodPatch, http.MethodDelete},
			TTL: 24 * time.Hour, Lock: time.Minute,
		},
		RateLimit: RateLimit{Enabled: true, Tiers: map[string]Tier{
			"guest":   {Limit: 60, Per: time.Minute},
			"default": {Limit: 300, Per: time.Minute},
		}},
	}
	for _, change := range configure {
		change(&cfg)
	}

	return &FusionStack{config: cfg}
}

// Register installs the package: the error renderer and, when request IDs are on, the global
// middleware that assigns them. It fails when the versioning configuration is invalid, such as a
// default newer than the latest version, with a message that says what to fix.
func (f *FusionStack) Register(app *laravel.Registrar) error {
	f.registry = nil
	if f.config.Versioning != nil {
		reg, err := newRegistry(f.config.Versioning)
		if err != nil {
			return err
		}
		f.registry = reg
	}

	f.production = app.Config().App.Env == config.Production
	if f.config.Auth && f.config.APIKeys {
		app.Migrations(apiKeysMigration)
	}
	if f.config.TrackUsage && f.config.Versioning != nil {
		app.Migrations(versionUsageMigration)
	}
	if f.config.Webhooks.Enabled {
		app.Migrations(webhooksMigration)
		app.Jobs(DeliverWebhook{})
	}
	// Webhook jobs and functions reach the package's settings through their context.
	app.Services(f)
	app.Errors(web.Errors{Render: f.render})
	app.Middleware(func(m *laravel.Middleware) {
		if f.config.RequestIDs {
			m.Global.Prepend(requestIDs{})
		}
		m.Global.Append(defaultCacheControl{})
	})

	return nil
}

// Handle resolves the request's API version, checks the route exists in it, runs the route (or
// the frozen handler that serves it to older versions), downgrades the response for older
// versions, and adds the Api-Version and deprecation headers.
func (f *FusionStack) Handle(r *web.Request, next web.Next) *web.Response {
	state := &requestState{stack: f, route: r.Method + " " + r.Route().URI}
	r = r.WithContext(context.WithValue(r.Context(), stateKey{}, state))
	client, err := f.resolveClient(r)
	if err != nil {
		return web.Fail(err)
	}
	state.client = client
	reg := f.registry
	if reg == nil {
		count, failure := f.hitRateLimit(r, client)
		if failure != nil {
			return web.Fail(failure)
		}

		return addRateLimitHeaders(r, count, f.guardIdempotency(r, state, "", func(r *web.Request) *web.Response {
			return f.applyHTTPCache(r, state, "", next(r))
		}))
	}

	// Errors here have no version yet, so they are sent without the version's headers.
	// The header, then the client's pinned version, then the default.
	requested := strings.TrimSpace(r.Header.Get(VersionHeader))
	if requested == "" && client != nil {
		requested = client.Version
	}
	version, failure := reg.resolve(requested, date.Now(r))
	if failure != nil {
		return web.Fail(failure)
	}
	if f.config.TrackUsage && client != nil {
		recordUsage(r, client, version)
	}

	route := state.route
	path := strings.TrimPrefix(r.URL.Path, "/")
	var res *web.Response
	if failure := reg.routeAvailable(route, r.Method, path, version); failure != nil {
		res = web.Fail(failure)
	} else {
		legacy, frozen := reg.legacyHandler(route, version)
		changes := reg.changesAfter(version, frozen)
		state.version, state.changes = &version, changes
		count, failure := f.hitRateLimit(r, client)
		if failure != nil {
			return reg.headers(version, web.Fail(failure))
		}
		res = f.guardIdempotency(r, state, version.String(), func(r *web.Request) *web.Response {
			if failure := upgradeRequest(r, state, route); failure != nil {
				return web.Fail(failure)
			}
			var res *web.Response
			if legacy != nil {
				res = legacy.Respond(r)
			} else {
				res = next(r)
			}
			res = f.applyHTTPCache(r, state, variant(version, changes), res)
			transformResponse(res, changes, route, state.requestTypes)

			return res
		})
		res = addRateLimitHeaders(r, count, res)
	}

	return reg.headers(version, res)
}

// variant names a version and the changes newer than it, for what differs between versions,
// such as ETags.
func variant(version Version, changes []VersionChange) string {
	descriptions := make([]string, len(changes))
	for i, change := range changes {
		descriptions[i] = change.Description
	}

	return version.String() + "\n" + strings.Join(descriptions, ",")
}

// requestState is what the middleware learned about a request, for its handler's queries.
type requestState struct {
	stack *FusionStack
	// version is the resolved version, or nil while versioning is off, with the changes newer
	// than it.
	version *Version
	changes []VersionChange
	// route is the route as version changes name it, such as GET /v1/orders/{order}.
	route string
	// client is the API client, or nil for a guest.
	client *ApiClient
	// scopeDenied is whether RequiresScope turned the request away.
	scopeDenied bool
	// cacheControl is the route's own Cache-Control, from CacheControl middleware.
	cacheControl string
	// requestTypes are the resource types in the request body.
	requestTypes []string
}

type stateKey struct{}

func stateOf(ctx context.Context) *requestState {
	state, _ := ctx.Value(stateKey{}).(*requestState)

	return state
}

// headers adds the Api-Version header and, for deprecated versions, Deprecation, Sunset and Link.
func (reg *registry) headers(version Version, res *web.Response) *web.Response {
	res.Header.Set(VersionHeader, version.String())
	d, ok := reg.deprecation(version)
	if !ok {
		return res
	}
	res.Header.Set("Deprecation", "@"+strconv.FormatInt(d.since.Unix(), 10))
	if !d.sunset.IsZero() {
		res.Header.Set("Sunset", d.sunset.UTC().Format(http.TimeFormat))
	}
	if url := cmp.Or(reg.changelog, reg.upgradeGuide); url != "" {
		res.Header.Set("Link", "<"+url+`>; rel="deprecation"; type="text/html"`)
	}

	return res
}

// upgradeRequest runs the version changes' request transforms, oldest first, on a JSON request
// body, so handlers only read the latest shape, and notes the body's resource types. A body that
// is not a JSON object is left for the handler to reject.
func upgradeRequest(r *web.Request, state *requestState, route string) error {
	changes := state.changes
	upgrades := slices.ContainsFunc(changes, func(change VersionChange) bool { return change.TransformRequest != nil })
	if !upgrades || r.Body == nil || r.Body == http.NoBody {
		return nil
	}
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mediaType != "application/json" && !strings.HasSuffix(mediaType, "+json") {
		return nil
	}
	// Reading through r.Body keeps Laravel Go's body limits and timeouts.
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return err
	}
	if doc, err := document.Decode(body); err == nil {
		if payload, ok := doc.(*document.Object); ok {
			types := document.Types(payload)
			for _, change := range changes {
				if change.TransformRequest != nil && appliesTo(change, types, route) {
					change.TransformRequest(payload)
				}
			}
			state.requestTypes = document.Types(payload)
			if upgraded, err := document.Encode(payload); err == nil {
				body = upgraded
			}
		}
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	r.ContentLength = int64(len(body))
	r.Header.Del("Content-Length")

	return nil
}

// transformResponse runs the version changes' response transforms, newest first, on a JSON
// response. An error document has no resources, so the request body's types count too: a
// validation error on POST /customers then gets the customers changes.
func transformResponse(res *web.Response, changes []VersionChange, route string, requestTypes []string) {
	if len(changes) == 0 || res.Body == nil || !strings.Contains(res.Header.Get("Content-Type"), "json") {
		return
	}
	doc, err := document.Decode(res.Body)
	if err != nil {
		return
	}
	types := document.Types(doc)
	for _, kind := range requestTypes {
		types = appendUnique(types, kind)
	}
	for i := len(changes) - 1; i >= 0; i-- {
		if changes[i].TransformResponse != nil && appliesTo(changes[i], types, route) {
			changes[i].TransformResponse(doc)
		}
	}
	if body, err := document.Encode(doc); err == nil {
		res.Body = body
		res.Header.Del("Content-Length")
	}
}
