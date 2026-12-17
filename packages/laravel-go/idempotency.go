package fusionstack

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/cache"
	"go.laravel.com/web"
)

// Idempotency keys, as the PHP package's Idempotency middleware handles them: a POST, PATCH or
// DELETE with an Idempotency-Key runs once, and retries with the same key get the stored response
// with Idempotent-Replayed: true. A retry must be the same request (the same version, query and
// body), or it gets a 422 idempotency_key_mismatch. While the first request runs, retries get a
// 409 idempotency_in_progress.
//
// Keys are scoped to the API client, then to a user signed in through Laravel's own
// authentication, and otherwise to the guest's address, as guest rate limits are.

const (
	// IdempotencyKeyHeader is the request header that carries the key.
	IdempotencyKeyHeader = "Idempotency-Key"
	// IdempotentReplayedHeader marks a replayed response.
	IdempotentReplayedHeader = "Idempotent-Replayed"
)

// Idempotency is api.idempotency in the PHP package.
type Idempotency struct {
	// Enabled honours Idempotency-Key headers. On by default.
	Enabled bool
	// Methods are the methods a key applies to: POST, PATCH and DELETE by default.
	Methods []string
	// TTL is how long responses are kept for retries, a day by default.
	TTL time.Duration
	// Lock is how long the first request holds its key while it runs, a minute by default.
	Lock time.Duration
	// Store names the cache store, or the default store when empty.
	Store string
}

// unstoredIdempotentHeaders belong to one delivery of the response, not to the response itself.
var unstoredIdempotentHeaders = []string{"Date", RequestIDHeader, "Set-Cookie"}

type storedResponse struct {
	Fingerprint string      `json:"fingerprint"`
	Status      int         `json:"status"`
	Headers     [][2]string `json:"headers"`
	Body        []byte      `json:"body"`
}

func digest(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\n")))

	return hex.EncodeToString(sum[:])
}

// guardIdempotency runs inner once per idempotency key. Requests without a key, with another
// method, or with idempotency off go straight to inner. version names the resolved version, so a
// retry under another version is a different request.
func (f *FusionStack) guardIdempotency(r *web.Request, state *requestState, version string, inner web.Next) *web.Response {
	settings := f.config.Idempotency
	key, sent := r.Header[http.CanonicalHeaderKey(IdempotencyKeyHeader)]
	if !sent || !settings.Enabled || !slices.Contains(settings.Methods, r.Method) {
		return inner(r)
	}
	if len(key[0]) == 0 || len(key[0]) > 255 {
		return web.Fail(NewError(CodeInvalidIdempotencyKey, "Use a unique value of up to 255 characters, such as a UUID.").
			SourceHeader(IdempotencyKeyHeader))
	}

	scope := "guest:" + r.IP()
	if state.client != nil {
		scope = "client:" + cmp.Or(state.client.IdempotencyScope, state.client.ID)
	} else if user := auth.ID(r); user != "" {
		scope = "user:" + user
	}
	store := idempotencyStore(r, settings.Store)
	storeKey := "fusion-stack:idempotency:" + digest(scope, r.Method, strings.TrimPrefix(r.URL.Path, "/"), key[0])

	// The body as the client sent it, before any version change upgrades it.
	var body []byte
	if r.Body != nil && r.Body != http.NoBody {
		var err error
		if body, err = io.ReadAll(r.Body); err != nil {
			return web.Fail(err)
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
	}
	fingerprint := digest(version, r.URL.RawQuery, string(body))

	if stored, ok, err := store.Get[storedResponse](r, storeKey); err == nil && ok {
		return replay(stored, fingerprint)
	}

	lock := store.Lock(strings.Replace(storeKey, "idempotency:", "idempotency-lock:", 1), settings.Lock)
	if acquired, err := lock.Acquire(r); err != nil || !acquired {
		return web.Fail(NewError(CodeIdempotencyInProgress, "A request with this Idempotency-Key is still running. Retry when it has finished.").
			SourceHeader(IdempotencyKeyHeader))
	}
	// Released on a context of its own, so a client that leaves does not leave the key locked.
	defer func() { _, _ = lock.Release(context.WithoutCancel(r.Context())) }()

	// The first request may have finished between the lookup and the lock.
	if stored, ok, err := store.Get[storedResponse](r, storeKey); err == nil && ok {
		return replay(stored, fingerprint)
	}

	res := inner(r)
	remember(r, store, storeKey, fingerprint, settings.TTL, state, res)

	return res
}

func idempotencyStore(ctx context.Context, name string) *cache.Cache {
	if name == "" {
		return cache.From(ctx)
	}

	return cache.Use(name)
}

func replay(stored storedResponse, fingerprint string) *web.Response {
	if stored.Fingerprint != fingerprint {
		return web.Fail(NewError(CodeIdempotencyKeyMismatch, "This Idempotency-Key was used for a different request. Use a new key for each new request.").
			SourceHeader(IdempotencyKeyHeader))
	}
	res := web.Text(string(stored.Body)).WithStatus(stored.Status)
	res.Header.Del("Content-Type")
	for _, header := range stored.Headers {
		res.Header.Add(header[0], header[1])
	}
	res.Header.Set(IdempotentReplayedHeader, "true")

	return res
}

// remember stores 2xx and 4xx responses. A 5xx, a 429 or a 401 says nothing final about the
// request, so it is not stored and the client can retry it: a 401 is about the caller's
// credentials, and a stored one would be replayed to them after they signed in. PHP checks scopes
// before it looks at the key, so a scope error is not stored either.
func remember(ctx context.Context, store *cache.Cache, key, fingerprint string, ttl time.Duration, state *requestState, res *web.Response) {
	status := cmp.Or(res.Status, http.StatusOK)
	storable := !state.scopeDenied && (status >= 200 && status < 300 ||
		status >= 400 && status < 500 && status != http.StatusUnauthorized && status != http.StatusTooManyRequests)
	if !storable || res.Body == nil && status != http.StatusNoContent {
		return
	}
	stored := storedResponse{Fingerprint: fingerprint, Status: status, Body: res.Body}
	for name, values := range res.Header {
		if slices.ContainsFunc(unstoredIdempotentHeaders, func(unstored string) bool { return strings.EqualFold(unstored, name) }) {
			continue
		}
		for _, value := range values {
			stored.Headers = append(stored.Headers, [2]string{name, value})
		}
	}
	// A store that can't be written only loses the replay; the request itself succeeded.
	_ = store.Put(ctx, key, stored, ttl)
}
