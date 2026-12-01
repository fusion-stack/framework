<p align="center">
  <a href="https://fusion-stack.dev">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://raw.githubusercontent.com/fusion-stack/framework/main/docs/public/logo-dark.svg">
      <img src="https://raw.githubusercontent.com/fusion-stack/framework/main/docs/public/logo-light.svg" alt="Fusion Stack" width="56" height="56">
    </picture>
  </a>
</p>

<h1 align="center">@fusion-stack/client</h1>

<p align="center">The typed TypeScript client for Fusion Stack APIs.</p>

<p align="center">
  <a href="https://fusion-stack.dev">Documentation</a> ·
  <a href="https://github.com/fusion-stack/framework">GitHub</a> ·
  <a href="https://github.com/fusion-stack/framework/blob/main/LICENSE">MIT license</a>
</p>

The TypeScript runtime and client generator for APIs built with [Fusion Stack](https://fusion-stack.dev). It has no dependencies beyond `fetch`, so it runs in browsers, Node 20+, Nuxt SSR and React Native.

## Generate a typed client

```sh
php artisan api:openapi > openapi.json
npx @fusion-stack/client generate openapi.json --out src/api
```

This writes `src/api/index.ts`: one interface per resource, an endpoint per operation, and the API version the spec describes. Commit it and regenerate when the API changes; the output is deterministic, so the diff shows exactly what changed. To stay on an older version, generate from that version's spec (`php artisan api:openapi --api-version=2026-06-01`).

## Call the API

```ts
import { ApiError, Client } from '@fusion-stack/client';
import { getV1Orders, postV1OrdersOrderCancel, version } from './api';

const api = new Client({
  baseUrl: 'https://api.example.com',
  version, // sent as Api-Version on every request
  token: () => auth.token, // sent as a bearer token
  cache: localStorage, // optional ETag cache; AsyncStorage works too
});

const { data: orders, links } = await api.call(getV1Orders, {
  query: (q) => q.include('customer').filter('status', 'in', ['paid', 'shipped']).sort('-total_cents').page({ size: 20 }),
});
orders[0]?.customer?.full_name; // JSON:API is flattened, with included resources nested

try {
  await api.call(postV1OrdersOrderCancel, { params: { order: 1 } });
} catch (error) {
  if (error instanceof ApiError) console.log(error.code, error.status, error.pointer, error.requestId);
}
```

- Include, field, filter and sort names are checked against the spec at compile time.
- Mutating requests get an `Idempotency-Key`, reused across retries, so retrying never repeats the action.
- Network errors, `429` (honouring `Retry-After`) and `5xx` are retried with exponential backoff. Requests that are not safe to repeat, such as a `POST` sent with `idempotencyKey: false`, retry only on `429`.
- `api.page(result)` fetches the next page from `links`.

## Verify webhooks

```ts
import { verifyWebhook } from '@fusion-stack/client';

const body = await request.text(); // the raw body: do not parse and re-serialise it
if (!(await verifyWebhook(body, request.headers.get('Webhook-Signature'), process.env.WEBHOOK_SECRET!))) {
  return new Response('Invalid signature', { status: 400 });
}
```
