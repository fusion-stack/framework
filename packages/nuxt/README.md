# @fusion-stack/nuxt

Nuxt module for APIs built with [Fusion Stack](https://fusion-stack.dev): runtime config, auth token handling, `useApi()` and SSR-safe `useApiData()`, on top of [`@fusion-stack/client`](../sdk-ts).

```sh
npm install @fusion-stack/nuxt @fusion-stack/client
npx @fusion-stack/client generate https://api.example.com/openapi.json --out api
```

```ts
// nuxt.config.ts
import { version } from './api';

export default defineNuxtConfig({
  modules: ['@fusion-stack/nuxt'],
  fusionStack: {
    baseUrl: 'https://api.example.com', // the browser's URL; leave empty to proxy through this site
    serverBaseUrl: 'http://api.internal', // optional: server-side rendering's URL, never sent to the browser
    version, // sent as Api-Version
    tokenCookie: 'fusion_stack_token', // the bearer token cookie; null for none
  },
});
```

`NUXT_PUBLIC_FUSION_STACK_BASE_URL` and `NUXT_FUSION_STACK_SERVER_BASE_URL` override the URLs at runtime.

```vue
<script setup lang="ts">
import { listOrders, cancelOrder } from '~/api';

const status = ref('paid');
// Rendered on the server, hydrated without refetching, refetched when `status` changes.
// The cache key is the request with its query in canonical order, so repeats share one fetch.
const { data, error, refresh } = await useApiData(listOrders, () => ({
  query: (q) => q.include('customer').filter('status', status.value).page({ size: 20 }),
}));
// data.value?.data is Order[], with customers nested; data.value?.links.next pages on.
// error.value?.data has the API's code, pointer and requestId.

const token = useApiToken(); // set after signing in, null to sign out
const api = useApi(); // the Client, for mutations
await api.call(cancelOrder, { params: { order: 1 } });
</script>
```

The server makes a client per request, so tokens never cross between visitors, and passes the page's `X-Request-Id` on to the API. In the browser, GET responses with an ETag are revalidated (`etagCache: false` turns that off).
