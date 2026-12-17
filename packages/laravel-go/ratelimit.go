package fusionstack

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/web"
)

// Rate limits per client, as the PHP package's RateLimit middleware sets them: each client's tier
// allows a number of requests per window (guests use the guest tier, by IP address), and
// responses carry RateLimit-Limit, RateLimit-Remaining and RateLimit-Reset. Over the limit, a
// request gets a 429 rate_limited with Retry-After.
//
// The windows are fixed, as Laravel's RateLimiter keeps them: the first request starts a window,
// and its count resets when the window ends. Counts live in the default cache store, so every
// server must share it, such as the database or redis store.

// RateLimit is api.rate_limit in the PHP package.
type RateLimit struct {
	// Enabled limits requests. On by default.
	Enabled bool
	// Tiers are the limits by name. Clients use their RateLimitTier, and guests guest; either
	// falls back to default when its tier is not set, so a mistyped tier never locks its owner
	// out. By default guests get 60 requests a minute and clients 300.
	Tiers map[string]Tier
}

// Tier allows Limit requests per Per. A Limit of 0 means no limit, such as for internal services.
type Tier struct {
	Limit int
	Per   time.Duration
}

// tierFor returns the client's tier, falling back to default.
func (l RateLimit) tierFor(client *ApiClient) (Tier, bool) {
	name := "guest"
	if client != nil {
		name = client.RateLimitTier
	}
	if tier, ok := l.Tiers[name]; ok && name != "" {
		return tier, true
	}
	tier, ok := l.Tiers["default"]

	return tier, ok
}

// counted is a request that counted against a limit, for its response's headers.
type counted struct {
	key   string
	limit int
}

// hitRateLimit counts the request against its client's limit, and returns the 429 for a request
// over it. A cache store that fails lets the request through, without headers.
func (f *FusionStack) hitRateLimit(r *web.Request, client *ApiClient) (*counted, error) {
	tier, ok := f.config.RateLimit.tierFor(client)
	if !f.config.RateLimit.Enabled || !ok || tier.Limit <= 0 {
		return nil, nil
	}
	store := cache.From(r)
	who := "ip:" + r.IP()
	if client != nil {
		who = "client:" + client.ID
	}
	key := "fusion-stack:rate-limit:" + digest(who)
	per := int64(tier.Per / time.Second)

	if tooManyAttempts(r, store, key, tier.Limit) {
		retryAfter := max(availableIn(r, store, key), 1)
		failure := NewError(CodeRateLimited, fmt.Sprintf("This client is limited to %d requests per %d seconds. Retry in %d seconds.", tier.Limit, per, retryAfter)).
			Meta("limit", tier.Limit).
			Meta("retry_after", retryAfter)
		for name, value := range rateLimitHeaders(tier.Limit, 0, retryAfter) {
			failure.WithHeader(name, value)
		}

		return nil, failure.WithHeader("Retry-After", strconv.FormatInt(retryAfter, 10))
	}

	// Laravel's RateLimiter::hit: the timer starts the window, and the count lives as long.
	if _, err := store.Add(r, key+":timer", date.Now(r).Unix()+per, tier.Per); err != nil {
		return nil, nil
	}
	if _, err := store.IncrementOrAdd(r, key, 1, tier.Per); err != nil {
		return nil, nil
	}

	return &counted{key: key, limit: tier.Limit}, nil
}

// addRateLimitHeaders adds the RateLimit-* headers to the response of a request that counted.
func addRateLimitHeaders(ctx context.Context, c *counted, res *web.Response) *web.Response {
	if c == nil {
		return res
	}
	store := cache.From(ctx)
	attempts, _, _ := store.Get[int](ctx, c.key)
	for name, value := range rateLimitHeaders(c.limit, max(c.limit-attempts, 0), availableIn(ctx, store, c.key)) {
		res.Header.Set(name, value)
	}

	return res
}

func rateLimitHeaders(limit, remaining int, reset int64) map[string]string {
	return map[string]string{
		"RateLimit-Limit":     strconv.Itoa(limit),
		"RateLimit-Remaining": strconv.Itoa(remaining),
		"RateLimit-Reset":     strconv.FormatInt(reset, 10),
	}
}

func tooManyAttempts(ctx context.Context, store *cache.Cache, key string, limit int) bool {
	if attempts, _, _ := store.Get[int](ctx, key); attempts < limit {
		return false
	}
	if running, _ := store.Has(ctx, key+":timer"); running {
		return true
	}
	// The window ended: start again, as RateLimiter::resetAttempts does.
	_ = store.Forget(ctx, key)

	return false
}

// availableIn returns the seconds until the window ends.
func availableIn(ctx context.Context, store *cache.Cache, key string) int64 {
	ends, ok, _ := store.Get[int64](ctx, key+":timer")
	if !ok {
		return 0
	}

	return max(ends-date.Now(ctx).Unix(), 0)
}
