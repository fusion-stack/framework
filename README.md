# Fusion Stack

Stripe-style date-based versioning, JSON:API responses, correct HTTP caching, idempotency and versioned webhooks for API-first Laravel projects, plus a generated TypeScript SDK for Nuxt and React Native clients.

This is the development monorepo, `fusion-stack/framework`. All issues and pull requests go here. PHP packages are split to read-only repos for Packagist on release.

| Path | Package |
| --- | --- |
| `packages/laravel` | `fusion-stack/laravel`, the core Composer package |
| `packages/sdk-ts` | `@fusion-stack/client`, the TypeScript runtime and generator |
| `packages/starter` | `fusion-stack/starter`, the API-only starter kit |
| `packages/starter-nuxt` | The full stack template: the starter kit as `api/`, a Nuxt app and the generated client |
| `packages/create` | `@fusion-stack/create`, which `npm create @fusion-stack` runs to create either kind of app |
| `docs` | The fusion-stack.dev docs site (VitePress) |
| `workbench` | Playground app for trying the package by hand |

## Requirements

PHP 8.4+ with `mbstring`, `intl`, `bcmath` and `pdo_sqlite`, Composer 2, and Node 22+.

## Getting started

```bash
composer install
npm install
composer check   # Pint, PHPStan and Pest
npm test
```

## Releasing

```bash
bin/release 0.2.0          # sets the versions, then commits and tags v0.2.0
git push origin main v0.2.0
```

Pushing the tag runs the release workflow: it checks the versions, runs CI, tags the read-only PHP repos (`fusion-stack/laravel`, `fusion-stack/mcp`, `fusion-stack/starter` and the `fusion-stack/starter-nuxt` template), which Packagist picks up, and publishes `@fusion-stack/client`, `@fusion-stack/nuxt` and `@fusion-stack/create` to npm with provenance. Every push to `main` also updates the read-only repos' `main` branches. The workflows need two repository secrets: `SPLIT_TOKEN`, which can push to the read-only repos, and `NPM_TOKEN`, which can publish to the `@fusion-stack` npm scope.

## Trying the package by hand

The `workbench/` directory is a Laravel 13 app, run by [Orchestra Testbench Workbench](https://packages.tools/workbench), with a small Customers and Orders API under `/v1` that uses the package.

```bash
composer serve   # resets and seeds the SQLite database, then serves on http://127.0.0.1:8000
```

Open `/` for a request console with example requests, or call the API directly:

```bash
curl -g 'http://127.0.0.1:8000/v1/orders?include=customer&fields[orders]=reference,status'
```

To work on the starter kit, install it against the local packages and use it like any Laravel app:

```bash
bin/starter-install
cd packages/starter && composer check && php artisan serve
```

`bin/starter-install` also links the kit as the full stack template's `api/`; `npm run dev --workspace @app/web` then serves the template's Nuxt app against it, with `API_URL` set to the kit's URL.

In an Amp orb, `amp orb services ensure` starts the playground, the starter kit and its Nuxt app, and the docs site, and prints their portal URLs.

## License

Fusion Stack is open source software licensed under the [MIT license](LICENSE).
