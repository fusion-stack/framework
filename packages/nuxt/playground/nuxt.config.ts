// The Nuxt playground: an app using @fusion-stack/nuxt against the Laravel playground API.
// Server-side rendering calls the API directly; the browser calls /v1 on this site, which Nitro
// proxies, so there is no CORS to set up. Regenerate the typed client with `npm run generate:api`.
const api = process.env.FUSION_STACK_API_URL ?? 'http://localhost:8000';

export default defineNuxtConfig({
  modules: ['../src/module'],
  compatibilityDate: '2026-11-30',
  devtools: { enabled: false },
  fusionStack: {
    serverBaseUrl: api,
    // The generated client's `version`, so requests match the types.
    version: '2026-11-30.atlas',
  },
  routeRules: {
    '/v1/**': { proxy: `${api}/v1/**` },
  },
});
