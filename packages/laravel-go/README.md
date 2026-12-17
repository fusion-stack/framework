# fusion-stack/laravel-go

[Fusion Stack](https://fusion-stack.dev) for [Laravel Go](https://laravel.com/go/docs): date-based API versioning, deprecation headers, request IDs, one JSON:API error format, JSON:API queries with includes, sparse fieldsets, filters, sorts and pagination, HTTP and response caching, API keys with scopes, idempotency keys, rate limits and version usage tracking. It sends what the `fusion-stack/laravel` PHP package sends, so `@fusion-stack/client`, `@fusion-stack/nuxt` and the docs work unchanged against it.

> Early work, developed in [`fusion-stack/framework`](https://github.com/fusion-stack/framework). It needs Go 1.27 and Laravel Go 0.4.

## Setup

List the package in `bootstrap/app.go`. It renders every error as a JSON:API error document and gives every request an ID. Then add it as middleware on your API routes, where it resolves the `Api-Version` header:

```go
stack := fusionstack.New(func(cfg *fusionstack.Config) {
	cfg.Versioning = &fusionstack.Versioning{
		Latest:     "2026-11-30",
		Versions:   map[string][]fusionstack.VersionChange{"2026-06-01": nil, "2026-11-30": {renameCustomerName}},
		Deprecated: map[string]fusionstack.Deprecation{"2026-06-01": {Sunset: "2027-06-01"}},
	}
})

laravel.Options{
	Packages: []laravel.Package{stack},
	Routes: laravel.Routes{
		APIPrefix: "/v1",
		API: func(route *routing.Router, _ *config.Config) {
			route.Middleware(stack).Group(func(route *routing.Router) {
				route.Get("/customers/{customer}", customers.Show)
			})
		},
	},
}
```

## Errors

Every error is sent as `application/vnd.api+json` with a stable `code` and the request ID in `meta.request_id`, including 404s for unknown paths, 405s with `Allow`, and validation errors with a `source` for each field. Fail with an `*fusionstack.Error` for codes of your own choosing:

```go
return web.Fail(fusionstack.NewError(fusionstack.CodeConflict, "The order has already shipped.").
	Pointer("/data/attributes/status"))
```

## Versioning

Handlers always see the latest shape. Each `VersionChange` upgrades older clients' JSON request bodies with `TransformRequest` and downgrades responses with `TransformResponse`, including validation errors about a body of its resource type. It can also add, remove or retire routes, or keep a frozen handler for older versions with `Legacy`:

```go
var renameCustomerName = fusionstack.VersionChange{
	Description: "customer.name renamed to customer.full_name",
	Resources:   []string{"customers"},
	TransformRequest: func(doc *document.Object) {
		document.RenameAttribute(doc, []string{"customers"}, "name", "full_name")
	},
	TransformResponse: func(doc any) {
		document.RenameAttribute(doc, []string{"customers"}, "full_name", "name")
	},
}
```

The `document` package reads and rewrites JSON without reordering keys or reformatting numbers.

## Queries

Describe each resource type once, in `Config.Resources`: its table, attributes and relationships. An `ApiQuery` then answers a list or show route with JSON:API `include`, `fields`, `filter`, `sort` and `page` parameters, rejecting anything it does not allow with an `invalid_query_parameter` or `invalid_page` error that names the parameter:

```go
cfg.Resources = []*fusionstack.Resource{
	fusionstack.NewResource("orders", "orders").
		Attribute("reference", fusionstack.String).
		Attribute("total_cents", fusionstack.Integer).
		Attribute("created_at", fusionstack.Timestamp).Nullable().
		BelongsTo("customer", "customers", "customer_id"),
	// customers …
}

var orders = fusionstack.NewQuery("orders").
	Includes("customer").
	Filter("total_cents", "gte", "lte").
	Sorts("created_at", "total_cents")

func ordersIndex(r *web.Request) *web.Response { return orders.Paginate(r) }
func ordersShow(r *web.Request) *web.Response  { return orders.Find(r, r.PathValue("order")) }
```

Lists use cursor pagination, newest first, unless the query calls `Offset(true)` for numbered pages with a total. `Scope` narrows a query for one route, and `FilterFunc` adds a filter of your own. Older versions filter, sort and select by their own field names: the package learns them from each change's `TransformRequest`.

## Caching

GET and HEAD responses carry `Vary`, and successful GETs a `Cache-Control` and a weak `ETag` that differs per version. An `If-None-Match` that matches gets a `304` without a body. `HTTPCache` in the config changes the defaults, and `CacheControl` sets one route's own:

```go
route.Get("/customers", customersIndex).Middleware(fusionstack.CacheControl("private, max-age=10"))
```

`CacheResponse` keeps a route's successful responses in a Laravel cache store, shared by every version and answered with `X-Response-Cache: hit`. Tags may name route parameters, and `FlushResponses` drops every entry with one of its tags:

```go
route.Get("/orders/{order}", ordersShow).
	Middleware(fusionstack.CacheResponse{TTL: time.Minute, Tags: []string{"orders:{order}", "customers"}})

// After order 5 changes:
fusionstack.FlushResponses(r, "orders", "orders:5")
```

## API keys and scopes

Requests with `Authorization: Bearer fs_live_…` or `fs_test_…` are resolved to an `ApiClient` from the `api_keys` table, which the package's migration creates. Only a SHA-256 hash of each key is stored. A key's pinned version applies when a request has no `Api-Version` header, and production turns `fs_test_` keys away unless `TestKeysInProduction` is on. `ClientResolver` adds your own authentication, tried first:

```go
id, plain, err := fusionstack.IssueAPIKey(ctx, fusionstack.IssueKey{
	Name: "Acme", Scopes: []string{"orders:*"}, Version: "2026-11-30.atlas",
})
```

`RequiresScope` turns away guests with a `401 unauthenticated` and clients without the scope with a `403 insufficient_scope`. `*` grants every scope, and `orders:*` every `orders:` scope. `fusionstack.Client(r)` returns the request's client, or nil for a guest:

```go
route.Post("/orders/{order}/cancel", cancel).Middleware(fusionstack.RequiresScope{Scope: "orders:write"})
```

## Idempotency keys

A POST, PATCH or DELETE with an `Idempotency-Key` runs once. Retries within a day get the stored response with `Idempotent-Replayed: true`, a retry that differs in version, query or body gets a `422 idempotency_key_mismatch`, and a retry while the first request still runs gets a `409 idempotency_in_progress`. Keys belong to the API client, then to a signed-in user, then to the guest's address. 5xx, 429 and 401 responses are not stored, so they can be retried. `Idempotency` in the config changes the methods, lifetime and cache store.

## Rate limits

Each client's tier allows a number of requests per window: guests get 60 a minute by address, and clients 300 unless their key names another tier. Responses carry `RateLimit-Limit`, `RateLimit-Remaining` and `RateLimit-Reset`, and a request over the limit gets a `429 rate_limited` with `Retry-After`. Counts live in the default cache store, so every server must share it:

```go
cfg.RateLimit.Tiers["sandbox"] = fusionstack.Tier{Limit: 3, Per: time.Minute}
```

## Version usage

Each request from an API client records that client's version for the day in `api_version_usage`, one row per client, version and UTC day, so you can see who still uses a version before you retire it. The cache keeps it to one write a day per client and version. `TrackUsage: false` turns it off.

## Webhooks

Endpoints subscribe to event types, with `*` wildcards such as `order.*`, and may pin an API version. Dispatching an event stores one delivery per subscribed endpoint and queues a `DeliverWebhook` job for each; register the job's migration and worker by leaving `Webhooks.Enabled` on. Each endpoint receives the document transformed to its version, signed in `Webhook-Signature` (`t=<unix>,v1=<HMAC-SHA256 of "t.body">`) with its `whsec_` secret:

```go
endpoint, _ := fusionstack.RegisterWebhookEndpoint(ctx, "https://example.com/hooks", []string{"order.*"}, "", "Orders")
doc, _ := orders.Document(r, id, "customer")
fusionstack.WebhookEvent{Type: "order.created", Document: doc}.Dispatch(r)
```

Failed attempts retry after `Webhooks.Backoff` (1 minute up to 12 hours), and an endpoint is disabled after `DisableAfter` deliveries fail in a row; `EnableWebhookEndpoint` turns it back on. Deliveries only go to public internet addresses, without following redirects, unless `AllowPrivateAddresses` is set. Receivers check a delivery with `VerifyWebhook`.

## Not yet in this package

The OpenAPI document, docs and console commands are in the PHP package and planned here.

## License

MIT.
