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
	"cmp"
	"context"
	"net/http"
	"strconv"
	"strings"

	laravel "go.laravel.com"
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
}

// New returns the package with the default settings, changed by each configure function.
func New(configure ...func(cfg *Config)) *FusionStack {
	cfg := Config{RequestIDs: true, ErrorPaths: []string{"*"}, PageSize: 25, MaxPageSize: 100, MaxIncludeDepth: 3}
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

	app.Errors(web.Errors{Render: f.render})
	if f.config.RequestIDs {
		app.Middleware(func(m *laravel.Middleware) {
			m.Global.Prepend(requestIDs{})
		})
	}

	return nil
}

// Handle resolves the request's API version, checks the route exists in it, runs the route (or
// the frozen handler that serves it to older versions), downgrades the response for older
// versions, and adds the Api-Version and deprecation headers.
func (f *FusionStack) Handle(r *web.Request, next web.Next) *web.Response {
	state := &requestState{stack: f, route: r.Method + " " + r.Route().URI}
	r = r.WithContext(context.WithValue(r.Context(), stateKey{}, state))
	reg := f.registry
	if reg == nil {
		return next(r)
	}

	// Errors here have no version yet, so they are sent without the version's headers.
	version, failure := reg.resolve(r.Header.Get(VersionHeader), date.Now(r))
	if failure != nil {
		return web.Fail(failure)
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
		if legacy != nil {
			res = legacy.Respond(r)
		} else {
			res = next(r)
		}
		transformResponse(res, changes, route)
	}

	return reg.headers(version, res)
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

// transformResponse runs the version changes' response transforms, newest first, on a JSON
// response.
func transformResponse(res *web.Response, changes []VersionChange, route string) {
	if len(changes) == 0 || res.Body == nil || !strings.Contains(res.Header.Get("Content-Type"), "json") {
		return
	}
	doc, err := document.Decode(res.Body)
	if err != nil {
		return
	}
	types := document.Types(doc)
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
