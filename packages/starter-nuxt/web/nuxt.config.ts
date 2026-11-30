import { version } from '@app/client';

// Server-side rendering calls the API directly. The browser calls /v1 on this site, which Nitro
// proxies to the API, so there is no CORS to set up and the token cookie stays first-party.
const api = process.env.API_URL ?? 'http://localhost:8000';

export default defineNuxtConfig({
  modules: ['@fusion-stack/nuxt'],
  compatibilityDate: '2026-11-30',
  devtools: { enabled: true },
  app: { head: { title: 'My App' } },
  fusionStack: {
    serverBaseUrl: api,
    // The version the generated client describes, sent as Api-Version, so responses match its types.
    version,
  },
  routeRules: {
    '/v1/**': { proxy: `${api}/v1/**` },
  },
});
