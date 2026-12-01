# Fusion Stack full stack starter

A [Fusion Stack](https://fusion-stack.dev) app in one repository: a Laravel API, a Nuxt frontend, and the typed client that connects them, generated from the API.

```text
api/              The Laravel API, from the API-only starter kit (fusion-stack/starter)
web/              The Nuxt app, using @fusion-stack/nuxt
packages/client/  The typed client, generated from api/openapi.json
scripts/          setup, dev and api
```

## Get started

You need PHP 8.4+, Composer 2 and Node 22+.

```sh
npm create @fusion-stack@latest my-app -- --nuxt
cd my-app
npm run dev     # the API on http://localhost:8000, the web app on http://localhost:3000
```

It asks whether to include the MCP server and webhooks, then copies this template, creates `api/` from the starter kit and generates the client. To do the same by hand, copy the template with `npx giget@latest gh:fusion-stack/starter-nuxt my-app`, then run `npm run setup` in it.

Sign in as `test@example.com` with the password `password`. Then commit everything, including `api/`: from here on it is your code.

## Changing the API

The frontend only knows the API through `packages/client`, which is generated. After changing an endpoint, resource, query or form request in `api/`:

```sh
npm run api
```

This checks every endpoint is described, writes `api/openapi.json` and regenerates `packages/client/index.ts`. Fix the type errors `npm run typecheck` then shows in `web/`: they are the places your change affects. Commit the three together, so a pull request shows the API change and what it means for the frontend in one diff. CI fails when they are out of date.

## How the web app talks to the API

- `web/nuxt.config.ts` sets the API's URL. Server-side rendering calls the API directly; the browser calls `/v1` on the web app, which Nuxt proxies to the API, so there is no CORS to set up. In production, set `API_URL` when you build, such as `API_URL=https://api.example.com npm run build`: the proxy and server rendering keep the URL the build had.
- Signing in (`web/app/pages/login.vue`) posts to the API's `/v1/tokens` and keeps the Sanctum token in a cookie, which `@fusion-stack/nuxt` sends with every request, on the server and in the browser. `web/app/middleware/auth.global.ts` sends signed-out visitors to the sign-in page.
- `web/app/pages/index.vue` lists, filters, pages, creates and deletes teams with the generated endpoints. Lists use `useApiData()`, which renders on the server; changes use `useApi().call()`.
- The client sends the API version it was generated from as `Api-Version`, so the responses always match its types.

See the [client project setup guide](https://fusion-stack.dev/guide/client-setup) for more, and `api/README.md` for the API itself.

## License

MIT.
