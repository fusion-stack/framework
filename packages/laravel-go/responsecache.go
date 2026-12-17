package fusionstack

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/zeebo/xxh3"
	"go.laravel.com/cache"
	"go.laravel.com/str"
	"go.laravel.com/web"

	"github.com/fusion-stack/laravel-go/document"
)

// The response cache, as the PHP package's ResponseCache middleware and #[CacheResponse]
// attribute do it: a route opts in, its successful GET responses are kept in a Laravel cache
// store, and later requests are answered from the store with X-Response-Cache: hit. Entries are
// tagged, and FlushResponses drops every entry with any of the tags it is given.
//
// The cached body is the latest version's, from before the version changes run, so every version
// shares an entry. Entries are scoped to the API client (guest without one) unless the route
// marks them Shared.

// ResponseCacheHeader says whether the store answered the request.
const ResponseCacheHeader = "X-Response-Cache"

const responseCachePrefix = "fusion-stack:response-cache:"

// generationTTL is how long tag generations last: they are replaced, never expired, as PHP keeps
// them forever.
const generationTTL = 10 * 365 * 24 * time.Hour

// unstoredHeaders belong to one delivery of the response.
var unstoredHeaders = []string{"Date", RequestIDHeader, "Cache-Control", ResponseCacheHeader, "Set-Cookie"}

// unorderedParameters are query parameters whose comma-separated values are sets, so their order
// does not matter.
var unorderedParameters = []string{"include", "fields"}

// ResponseCache is api.response_cache in the PHP package.
type ResponseCache struct {
	// Enabled caches routes with CacheResponse. On by default.
	Enabled bool
	// Store names the cache store, or the default store when empty.
	Store string
}

// CacheResponse is route middleware that caches a route's successful GET responses, as
// #[CacheResponse] does in PHP. Tags may name route parameters, such as orders:{order}:
//
//	route.Get("/orders/{order}", orders.Show).
//		Middleware(fusionstack.CacheResponse{TTL: time.Minute, Tags: []string{"orders:{order}", "customers"}})
//
// It goes inside the Fusion Stack middleware. A hit answers without running the middleware listed
// after this one, so list middleware that must always run, such as CacheControl, before it.
type CacheResponse struct {
	// TTL is how long an entry is kept.
	TTL time.Duration
	// Tags are the tags whose FlushResponses drops these entries.
	Tags []string
	// Shared shares entries between every client, for responses that are the same for everyone.
	Shared bool
}

type cachedResponse struct {
	Status  int         `json:"status"`
	Headers [][2]string `json:"headers"`
	Body    []byte      `json:"body"`
}

// Handle answers from the cache, or runs the route and stores its response.
func (c CacheResponse) Handle(r *web.Request, next web.Next) *web.Response {
	state := stateOf(r.Context())
	if state == nil || !state.stack.config.ResponseCache.Enabled || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
		return next(r)
	}
	store := responseStore(r, state.stack.config.ResponseCache.Store)

	var account any = "guest"
	if client := state.client; client != nil {
		account = client.ID
	}
	if c.Shared {
		account = nil
	}
	tags := make([]string, len(c.Tags))
	for i, tag := range c.Tags {
		tags[i] = tagFor(tag, r)
	}
	entry, err := entryKey(r, store, requestKey(r, nil, account), tags)
	if err != nil {
		return web.Fail(err)
	}
	cached, hit, err := store.Get[cachedResponse](r, entry)
	if err != nil {
		return web.Fail(err)
	}
	if hit {
		return cached.response()
	}

	res := next(r)
	// A HEAD response has no body to keep; the next GET stores it.
	if (res.Status != 0 && res.Status != http.StatusOK) || res.Cause() != nil || r.Method == http.MethodHead ||
		res.Body == nil || res.Header.Get("Set-Cookie") != "" || len(res.Cookies()) > 0 {
		return res
	}
	cached = cachedResponse{Status: http.StatusOK, Body: res.Body}
	for name, values := range res.Header {
		if slices.ContainsFunc(unstoredHeaders, func(unstored string) bool { return strings.EqualFold(unstored, name) }) {
			continue
		}
		for _, value := range values {
			cached.Headers = append(cached.Headers, [2]string{name, value})
		}
	}
	if err := store.Put(r, entry, cached, c.TTL); err != nil {
		return web.Fail(err)
	}
	res.Header.Set(ResponseCacheHeader, "miss")

	return res
}

func (c cachedResponse) response() *web.Response {
	res := web.Text(string(c.Body)).WithStatus(c.Status)
	res.Header.Del("Content-Type")
	for _, header := range c.Headers {
		res.Header.Add(header[0], header[1])
	}
	res.Header.Set(ResponseCacheHeader, "hit")

	return res
}

// FlushResponses drops every cached response stored with any of the tags, such as orders and
// orders:5 after order 5 changes. Inside a request it uses the configured store.
func FlushResponses(ctx context.Context, tags ...string) error {
	name := ""
	if state := stateOf(ctx); state != nil {
		name = state.stack.config.ResponseCache.Store
	}
	store := responseStore(ctx, name)
	for _, tag := range tags {
		if err := store.Put(ctx, responseCachePrefix+"tag:"+tag, str.Random(16), generationTTL); err != nil {
			return err
		}
	}

	return nil
}

func responseStore(ctx context.Context, name string) *cache.Cache {
	if name == "" {
		return cache.From(ctx)
	}

	return cache.Use(name)
}

var routeParameter = regexp.MustCompile(`\{(\w+)\}`)

// tagFor fills in a tag's route parameters, such as {order} in orders:{order}.
func tagFor(tag string, r *web.Request) string {
	return routeParameter.ReplaceAllStringFunc(tag, func(parameter string) string {
		return r.PathValue(parameter[1 : len(parameter)-1])
	})
}

// requestKey is the request's response cache key, as the PHP package's CacheKey makes it: the
// method (HEAD as GET), path, version, account and query, with include and fields values in any
// order. A nil version shares the entry between every version.
func requestKey(r *web.Request, version, account any) string {
	parts := document.NewObject(
		"method", "GET",
		"path", "/"+strings.TrimPrefix(r.URL.Path, "/"),
		"version", version,
		"account", account,
		"query", normaliseQuery(parseQuery(r.URL.RawQuery), ""),
	)

	return fmt.Sprintf("fusion-stack:%x", xxh3.HashString128(phpJSON(parts)).Bytes())
}

// normaliseQuery sorts the parameters by name, and the values of unordered ones.
func normaliseQuery(query *document.Object, parent string) *document.Object {
	members := slices.Clone(query.Members)
	slices.SortStableFunc(members, func(a, b document.Member) int { return strings.Compare(a.Name, b.Name) })
	sorted := &document.Object{}
	for _, member := range members {
		set := parent
		if set == "" {
			set = member.Name
		}
		value := member.Value
		switch v := value.(type) {
		case *document.Object:
			value = normaliseQuery(v, set)
		case string:
			if slices.Contains(unorderedParameters, set) {
				values := strings.Split(v, ",")
				slices.Sort(values)
				value = strings.Join(values, ",")
			}
		}
		sorted.Set(member.Name, value)
	}

	return sorted
}

// phpJSON writes JSON as PHP's json_encode does by default: / and non-ASCII characters escaped,
// and an empty object as [].
func phpJSON(value any) string {
	switch v := value.(type) {
	case nil:
		return "null"
	case bool:
		return strconv.FormatBool(v)
	case string:
		var out strings.Builder
		out.WriteByte('"')
		for _, unit := range utf16.Encode([]rune(v)) {
			switch {
			case unit == '"':
				out.WriteString(`\"`)
			case unit == '\\':
				out.WriteString(`\\`)
			case unit == '/':
				out.WriteString(`\/`)
			case unit == '\b':
				out.WriteString(`\b`)
			case unit == '\f':
				out.WriteString(`\f`)
			case unit == '\n':
				out.WriteString(`\n`)
			case unit == '\r':
				out.WriteString(`\r`)
			case unit == '\t':
				out.WriteString(`\t`)
			case unit >= 0x20 && unit <= 0x7E:
				out.WriteByte(byte(unit))
			default:
				fmt.Fprintf(&out, `\u%04x`, unit)
			}
		}
		out.WriteByte('"')

		return out.String()
	case []any:
		items := make([]string, len(v))
		for i, item := range v {
			items[i] = phpJSON(item)
		}

		return "[" + strings.Join(items, ",") + "]"
	case *document.Object:
		if v.Len() == 0 {
			return "[]"
		}
		members := make([]string, len(v.Members))
		for i, member := range v.Members {
			members[i] = phpJSON(member.Name) + ":" + phpJSON(member.Value)
		}

		return "{" + strings.Join(members, ",") + "}"
	}
	encoded, _ := document.Encode(value)

	return string(encoded)
}

// entryKey is the store key for an entry: the request's key with the current generation of each
// tag, so flushing a tag (giving it a new generation) leaves its old entries unread until they
// expire.
func entryKey(ctx context.Context, store *cache.Cache, key string, tags []string) (string, error) {
	tags = slices.Clone(tags)
	slices.Sort(tags)
	tags = slices.Compact(tags)
	generations := &document.Object{}
	for _, tag := range tags {
		tagKey := responseCachePrefix + "tag:" + tag
		generation, ok, err := store.Get[string](ctx, tagKey)
		if err != nil {
			return "", err
		}
		if !ok {
			if _, err := store.Add(ctx, tagKey, str.Random(16), generationTTL); err != nil {
				return "", err
			}
			if generation, _, err = store.Get[string](ctx, tagKey); err != nil {
				return "", err
			}
		}
		generations.Set(tag, generation)
	}
	encoded, err := document.Encode(generations)
	if err != nil {
		return "", err
	}

	return fmt.Sprintf("%s%x", responseCachePrefix, xxh3.HashString128(key+"\n"+string(encoded)).Bytes()), nil
}
