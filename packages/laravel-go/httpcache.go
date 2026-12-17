package fusionstack

import (
	"cmp"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/zeebo/xxh3"
	"go.laravel.com/web"
)

// HTTP caching, as the PHP package's HttpCache middleware does it: GET and HEAD responses carry
// Vary, successful ones Cache-Control and a weak ETag, and an If-None-Match that matches gets a
// 304 Not Modified without a body. Every other response gets Symfony's default Cache-Control:
// no-cache, private.

// HTTPCache is api.http_cache in the PHP package.
type HTTPCache struct {
	// ETags gives successful GET responses a weak ETag and answers a matching If-None-Match with
	// a 304. On by default.
	ETags bool
	// CacheControl is the Cache-Control of successful GET responses whose route sets none with
	// CacheControl, "private, no-cache" by default. Empty leaves the handler's own, or the
	// default no-cache, private.
	CacheControl string
	// Vary is the request headers GET and HEAD responses vary on, Api-Version, Authorization and
	// Accept by default. Api-Version is left out while versioning is off.
	Vary []string
}

// CacheControl is route middleware that sets a route's Cache-Control for its successful GET
// responses, in place of HTTPCache.CacheControl, as cache-control: route middleware does in PHP:
//
//	route.Get("/customers", customers.Index).Middleware(fusionstack.CacheControl("private, max-age=10"))
//
// It goes inside the Fusion Stack middleware.
type CacheControl string

// Handle notes the route's Cache-Control for the Fusion Stack middleware.
func (c CacheControl) Handle(r *web.Request, next web.Next) *web.Response {
	if state := stateOf(r.Context()); state != nil {
		state.cacheControl = string(c)
	}

	return next(r)
}

// defaultCacheControl is global middleware that gives every response without a Cache-Control
// Symfony's default.
type defaultCacheControl struct{}

func (defaultCacheControl) Handle(r *web.Request, next web.Next) *web.Response {
	res := next(r)
	if res.Header.Get("Cache-Control") == "" {
		value := "no-cache, private"
		if res.Header.Get("Last-Modified") != "" || res.Header.Get("Expires") != "" {
			value = "must-revalidate, private"
		}
		res.Header.Set("Cache-Control", value)
	}

	return res
}

// normalizeCacheControl writes Cache-Control as Symfony does: private added when neither public,
// private nor s-maxage is set, and the directives sorted by name.
func normalizeCacheControl(value string) string {
	type directive struct{ name, value string }
	var directives []directive
	for part := range strings.SplitSeq(value, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name, value, hasValue := strings.Cut(part, "=")
		d := directive{name: strings.ToLower(strings.TrimSpace(name))}
		if hasValue {
			d.value = "=" + strings.TrimSpace(value)
		}
		directives = append(directives, d)
	}
	if !slices.ContainsFunc(directives, func(d directive) bool {
		return d.name == "public" || d.name == "private" || d.name == "s-maxage"
	}) {
		directives = append(directives, directive{name: "private"})
	}
	slices.SortStableFunc(directives, func(a, b directive) int { return strings.Compare(a.name, b.name) })
	directives = slices.CompactFunc(directives, func(a, b directive) bool { return a.name == b.name })
	written := make([]string, len(directives))
	for i, d := range directives {
		written[i] = d.name + d.value
	}

	return strings.Join(written, ", ")
}

// etagMatches reports whether an If-None-Match value matches an entity tag, comparing weakly.
func etagMatches(ifNoneMatch, etag string) bool {
	opaque := func(tag string) string { return strings.TrimPrefix(strings.TrimSpace(tag), "W/") }
	for tag := range strings.SplitSeq(ifNoneMatch, ",") {
		if tag = strings.TrimSpace(tag); tag == "*" || opaque(tag) == opaque(etag) {
			return true
		}
	}

	return false
}

// applyHTTPCache is the caching step. variant names the version and the changes newer than it,
// so each version has its own ETag. It runs on the response the handler wrote, before the
// version changes transform it, so a 304 skips them.
func (f *FusionStack) applyHTTPCache(r *web.Request, state *requestState, variant string, res *web.Response) *web.Response {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return res
	}
	cache := f.config.HTTPCache

	// One header line: some proxies read only the first Vary line.
	var vary []string
	for _, line := range res.Header.Values("Vary") {
		for name := range strings.SplitSeq(line, ",") {
			if name = strings.TrimSpace(name); name != "" {
				vary = append(vary, name)
			}
		}
	}
	for _, name := range cache.Vary {
		if strings.EqualFold(name, VersionHeader) && f.registry == nil {
			continue
		}
		if !slices.ContainsFunc(vary, func(known string) bool { return strings.EqualFold(known, name) }) {
			vary = append(vary, name)
		}
	}
	if len(vary) > 0 {
		res.Header.Set("Vary", strings.Join(vary, ", "))
	}

	if res.Status != 0 && res.Status != http.StatusOK {
		return res
	}
	if cacheControl := cmp.Or(state.cacheControl, cache.CacheControl); cacheControl != "" {
		res.Header.Set("Cache-Control", normalizeCacheControl(cacheControl))
	}
	if !cache.ETags {
		return res
	}

	etag := res.Header.Get("ETag")
	if etag == "" {
		// PHP hashes the body it sends, and a HEAD response has none.
		if r.Method == http.MethodHead || len(res.Body) == 0 {
			return res
		}
		hash := xxh3.Hash128(append([]byte(variant+"\n"), res.Body...)).Bytes()
		etag = fmt.Sprintf(`W/"%x"`, hash)
		res.Header.Set("ETag", etag)
	}
	ifNoneMatch := r.Header.Get("If-None-Match")
	if ifNoneMatch == "" || !etagMatches(ifNoneMatch, etag) {
		return res
	}

	// Without a body, the version changes have nothing to transform.
	res.Status, res.Body = http.StatusNotModified, nil
	res.Header.Del("Content-Type")
	res.Header.Del("Content-Length")

	return res
}
