# fusion-stack/laravel-go

[Fusion Stack](https://fusion-stack.dev) for [Laravel Go](https://laravel.com/go/docs): date-based API versioning, deprecation headers, request IDs and one JSON:API error format. It sends what the `fusion-stack/laravel` PHP package sends, so `@fusion-stack/client`, `@fusion-stack/nuxt` and the docs work unchanged against it.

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

Handlers always see the latest shape. Each `VersionChange` downgrades responses for older versions, and can add, remove or retire routes, or keep a frozen handler for older versions with `Legacy`:

```go
var renameCustomerName = fusionstack.VersionChange{
	Description: "customer.name renamed to customer.full_name",
	Resources:   []string{"customers"},
	TransformResponse: func(doc any) {
		document.RenameAttribute(doc, []string{"customers"}, "full_name", "name")
	},
}
```

The `document` package reads and rewrites JSON without reordering keys or reformatting numbers.

## Not yet in this package

Request transforms, query parameters, HTTP and response caching, idempotency, API keys and scopes, rate limits, version usage, webhooks, the OpenAPI document, docs and console commands are in the PHP package and planned here.

## License

MIT.
