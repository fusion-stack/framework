# The Fusion Stack API format

Fusion Stack has two server packages: `fusion-stack/laravel` (PHP, `packages/laravel`) and `fusion-stack-laravel-rust` (Laravel for Rust, `packages/laravel-rust`), and a third is starting: `fusion-stack/laravel-go` (Laravel Go, `packages/laravel-go`), which so far covers errors, request IDs, versioning, queries, caching, API keys, idempotency, rate limits, version usage and webhooks. They must send the same responses byte for byte, so `@fusion-stack/client`, `@fusion-stack/nuxt` and the docs work against either. This folder defines that format as data and tests.

| File | What it is |
| --- | --- |
| `error-codes.json` | Every error code with its HTTP status and title, and the code a bare status falls back to. |
| `webhook-addresses.json` | IP addresses a webhook delivery may connect to, and those it must refuse unless private addresses are allowed. Each package tests its check against them. |
| `conformance/*.yaml` | HTTP request and expected-response cases, one file per area. |
| `conformance/conformance.test.ts` | The Vitest runner that sends the cases to a playground. |
| `sync.ts` | Writes each package's copy of the files above. |

## Changing the format

1. Edit the file here, never a package's copy. `npm run spec:sync` writes the copies (`packages/laravel/resources/error-codes.json`, `packages/laravel-rust/resources/error-codes.json`, `packages/laravel-go/resources/error-codes.json`, `packages/sdk-ts/src/error-codes.ts`, and `webhook-addresses.json` under each server package's tests). Packages are split to their own repos, so they cannot read this folder. CI fails when a copy differs (`npm run spec:sync:check`).
2. Add or change the conformance cases for the behavior.
3. Change both packages in the same pull request, and run the cases against both playgrounds:

```sh
FUSION_STACK_CONFORMANCE_URL=http://localhost:8000 npm test -w spec   # workbench/php
FUSION_STACK_CONFORMANCE_URL=http://localhost:8010 npm test -w spec   # workbench/rust
FUSION_STACK_CONFORMANCE_URL=http://localhost:8020 npm test -w spec   # workbench/go (errors, request IDs, versioning, queries, caching, auth, idempotency and rate limits pass so far)
```

A feature only one package has yet, such as idempotency in PHP, keeps its tests in that package until the other catches up.

## Conformance cases

```yaml
- name: unknown version is rejected
  request: { method: GET, path: /v1/orders, headers: { Api-Version: 1999-01-01 } }
  response:
    status: 400
    headers: { Content-Type: application/vnd.api+json, X-Request-Id: '/^req_/' }
    json: { errors: [{ code: invalid_api_version }] }
```

- Header names are case-insensitive. A value is matched exactly, or as a regular expression when written `'/…/'` (quote it, or YAML reads it differently). `$absent` means the header must not be sent.
- `json` is matched as a subset: objects may have more keys, arrays must have the same length. `$absent` means the key must be missing.
- Every error object's `meta.request_id` must equal the response's `X-Request-Id`, so cases don't repeat that check.

## The format

The behaviors both packages implement today. `docs/reference/http.md` documents them for API users.

### Errors

- `Content-Type: application/vnd.api+json` and a body of `{"errors": [...]}`, also for errors the framework raises, such as unknown routes, wrong methods and validation failures.
- Each error object has `status` (a string), `code`, `title` and `detail`, then `source`, `links` and `meta` when they have members, in that order.
- `code`, `status` and `title` come from `error-codes.json`. A status without its own code uses the `fallbacks` table; any other `5xx` is `server_error` and anything else `http_error`, whose title is the status's reason phrase.
- `5xx` details never leak internals: `An unexpected error occurred.`
- Validation errors are `422 validation_failed`, one object per message, with `source.parameter` (such as `page[size]`) for query string fields, otherwise `source.pointer`: `/data/attributes/<field>` for JSON:API request bodies and `/<field>` for others. The detail is the message without the field's name.
- A wrong method is `405 method_not_allowed` with `Allow` listing the methods as `GET, HEAD`, and the detail ends `Supported methods: GET, HEAD.`

### Request IDs

- Every response has `X-Request-Id`. An incoming one of up to 128 letters, digits, `.`, `_`, `:` or `-` is kept. Otherwise the ID is `req_` and a lowercase ULID.
- Every error object has the same ID in `meta.request_id`.

### Versioning

- Clients send `Api-Version: YYYY-MM-DD`, optionally with a name, as `2026-11-30.atlas`. Responses carry the `Api-Version` they were served in.
- Without the header, the default version is used. An unknown or malformed version is `400 invalid_api_version`, a retired one `410 api_version_retired`, and one in a brownout window `410 api_version_brownout` with `Retry-After`.
- A route added in a later version is `404` to older versions; a removed route is `404` from the version that removed it; a route made unavailable to older versions is `410 endpoint_unavailable_for_version`.
- Response documents are downgraded through each version change between the latest version and the client's, newest first, and request bodies upgraded oldest first. Key order is kept, and error pointers follow renamed attributes.

### Deprecation

- A deprecated version's responses carry `Deprecation: @<unix time>`, `Sunset: <HTTP date>` once a sunset is set, and `Link: <changelog>; rel="deprecation"; type="text/html"` when a changelog URL is configured.
- Unless configured otherwise, versions older than the newest two are deprecated from the date of the version two after them.

### Only in the PHP package so far

Rate limit headers, idempotency, ETags and `Cache-Control`, the response cache, JSON:API queries, API keys and webhooks. See `docs/reference/http.md` and the spec in the pull request that added this folder for the plan to bring them to the Rust package.
