# Calling the API

A Fusion Stack API is plain HTTP and JSON, so any language can call it. This guide covers what every client needs to know, then shows a small client in JavaScript, Laravel and Python. For a typed TypeScript client generated from your API, see [Client project setup](./client-setup); it has sections for Nuxt, React Native and Node.

The examples call an orders API at `http://localhost:8000/v1`, such as the playground in the [Fusion Stack repository](https://github.com/fusion-stack/framework). An app with Fusion Stack [added to it](../getting-started/existing-app) serves it under `/api/v1` instead.

## The contract

| What | How |
| --- | --- |
| Authentication | `Authorization: Bearer fs_live_…` with an API key from `php artisan api:key:create`, or a token from another configured guard, such as Sanctum. |
| Version | `Api-Version: 2026-11-30.atlas`, when the API has versioning on. Without it, a request gets the key's pinned version or the API's default. |
| Documents | `Content-Type: application/vnd.api+json` and [JSON:API](../concepts/json-api) bodies: `{ "data": { "type", "id", "attributes", "relationships" } }`. |
| Queries | `include`, `fields[type]`, `filter[field]`, `sort` and `page[size]`. Anything the endpoint does not allow is a `400`. |
| Pagination | Follow `links.next` until it is `null`. Do not build page URLs yourself: cursors are opaque. |
| Errors | `{ "errors": [{ "status", "code", "detail", "source", "meta": { "request_id" } }] }`. Branch on `code`, never on the text. |
| Retries | Send an `Idempotency-Key` with `POST`, `PATCH` and `DELETE`, and reuse it when you retry. On a `429`, wait for `Retry-After` seconds. |
| Caching | Send a response's `ETag` back in `If-None-Match`. A `304` means your copy is still current. |

The [HTTP headers reference](../reference/http) lists every header, and the [errors reference](../reference/errors) every error code. The API reference at `/docs` documents each endpoint, and `/docs/openapi.json` is the same as an OpenAPI 3.1 document.

## With curl

List paid orders with their customers, two at a time, largest first:

```sh
curl -g "localhost:8000/v1/orders?filter[status]=paid&include=customer&sort=-total_cents&page[size]=2" \
  -H "Authorization: Bearer $KEY"
```

```json
{
  "data": [
    {
      "id": "11",
      "type": "orders",
      "attributes": { "reference": "ORD-2F9ENKQD", "status": "paid", "total_cents": 49522, "currency": "GBP", "created_at": "2026-12-01T12:20:10.000000Z" },
      "relationships": { "customer": { "data": { "id": "4", "type": "customers" } } }
    },
    …
  ],
  "included": [{ "id": "4", "type": "customers", "attributes": { … } }],
  "links": {
    "first": "http://localhost:8000/v1/orders?include=customer&filter%5Bstatus%5D=paid&sort=-total_cents&page%5Bsize%5D=2",
    "prev": null,
    "next": "http://localhost:8000/v1/orders?include=customer&filter%5Bstatus%5D=paid&sort=-total_cents&page%5Bsize%5D=2&page%5Bafter%5D=eyJ…"
  },
  "meta": { "page": { "size": 2 } }
}
```

`-g` stops curl reading the `[` in the query string as a pattern. The related customers are in `included`, once each, however many orders share them.

Create an order. The `Idempotency-Key` makes the request safe to send again:

```sh
curl -X POST localhost:8000/v1/orders \
  -H "Authorization: Bearer $KEY" \
  -H "Content-Type: application/vnd.api+json" \
  -H "Idempotency-Key: 0b7c6a52-7d4e-4f0a-9d55-3f1c2e8a9b10" \
  -d '{"data":{"type":"orders","attributes":{"total_cents":4999,"currency":"GBP"},"relationships":{"customer":{"data":{"type":"customers","id":"1"}}}}}'
```

The response is a `201` with the new order. Sending the same request with the same key again returns the same order with `Idempotent-Replayed: true`, and creates nothing.

A request that fails validation gets one error per problem, each pointing at the field at fault:

```json
{
  "errors": [
    {
      "status": "422",
      "code": "validation_failed",
      "title": "Validation failed",
      "detail": "This field must be at least 0.",
      "source": { "pointer": "/data/attributes/total_cents" },
      "meta": { "request_id": "req_01m8rrzq8wq077fmxfwvqt5z3v" }
    }
  ]
}
```

## A small client

Each example below does the same four things, which most clients need:

- sends the key, the version and the JSON:API content type on every request;
- turns error documents into an exception carrying the `code` and `request_id`;
- waits for `Retry-After` and tries again when rate limited;
- follows `links.next` to read every page.

::: code-group
<<< @/guide/code/calling/api.mjs [JavaScript (fetch)]
<<< @/guide/code/calling/ShopApi.php [Laravel (Http)]
<<< @/guide/code/calling/api.py [Python (requests)]
:::

The JavaScript client is used like this, and the others the same way:

::: code-group
<<< @/guide/code/calling/example.mjs [example.mjs]
:::

```text
11 ORD-2F9ENKQD 49522
9 ORD-ZBF434VF 7732
7 ORD-1QVWBSWM 14806
created 17
404 not_found req_01m8rs1sen11cp5jkm27shadyv
```

Generate a new `Idempotency-Key` for each operation, not for each attempt: a retry of the same order must send the same key, or the API cannot tell it from a second order.

## Handling errors

The `code` is stable; the `detail` is for people and may change. Handle the codes your client can do something about, and report the rest with their `request_id`, which the API's logs are searchable by.

| Code | What to do |
| --- | --- |
| `rate_limited` | Wait `Retry-After` seconds, then retry. `RateLimit-Remaining` on every response shows how close you are. |
| `validation_failed` | Show each error next to the field its `source.pointer` names. |
| `unauthenticated` | The key is missing, wrong, expired or revoked. Retrying will not help. |
| `insufficient_scope` | The key lacks `meta.required_scope`. Ask for a key with it. |
| `idempotency_in_progress` | The first request with this key is still running. Retry shortly with the same key. |
| `idempotency_key_mismatch` | The key was used for a different request. Use a new key. |
| `api_version_brownout` | Your version is about to be retired. Retry after `Retry-After`, and upgrade. |
| `server_error`, `service_unavailable` | Retry with backoff, with the same `Idempotency-Key`. |

## Versions

Send `Api-Version` with the version your client was written for, and change it only when you upgrade, so the API never changes under you. A response in a deprecated version carries `Deprecation` and `Sunset` headers: log them, so you hear about them before the sunset. The changelog at `/docs/changelog` says what each version changed.

API keys created while versioning is on are pinned to the latest version, so a client that sends no `Api-Version` still gets a stable API. Sending the header makes the version visible in your own code.

## Conditional requests

To poll a resource cheaply, keep its `ETag` and send it back:

```sh
curl -i localhost:8000/v1/orders/1 -H "Authorization: Bearer $KEY" -H 'If-None-Match: W/"f669a36b01671ca2decf7179d5dd8192"'
```

```text
HTTP/1.1 304 Not Modified
```

A `304` has no body: use the copy you have. Browsers do this on their own; other clients need a few lines, or an HTTP cache such as `requests-cache` or Guzzle's cache middleware. See [Caching](../concepts/caching).

## Generated clients

The API's OpenAPI document describes every endpoint, query parameter, body and error, in the version you ask for:

```sh
curl -o openapi.json "https://api.example.com/docs/openapi.json?version=2026-11-30.atlas"
```

- **TypeScript:** `@fusion-stack/client` generates a client that knows your includes, filters and sorts, and flattens resources so `order.customer?.full_name` just works. See [Client project setup](./client-setup), with its sections for Nuxt, React Native and Node.
- **Other languages:** any OpenAPI 3.1 generator reads the document, such as [openapi-generator](https://openapi-generator.tech) for Java, Go, C#, Swift and others, or [openapi-python-client](https://github.com/openapi-generators/openapi-python-client) for Python:

  ```sh
  uvx openapi-python-client generate --path openapi.json --meta none --output-path shop_api
  ```

  These generators model the JSON:API documents as they are, with `data`, `attributes` and `included`, so you read `order.attributes.total_cents`. Their function names come from each operation, such as `get_v1_orders`.

Regenerate when you upgrade to a new API version, not on every release: a pinned version does not change.

## AI agents

To let AI assistants call the API, serve chosen endpoints as tools with the [MCP server](./mcp) rather than giving an agent an HTTP client. Each tool call still goes through the same keys, scopes, rate limits and idempotency.
