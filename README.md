<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/public/logo-dark.svg">
    <img src="docs/public/logo-light.svg" alt="" width="72" height="72">
  </picture>
  <br>
  Fusion Stack
</h1>

<p align="center"><strong>Ship APIs you never have to break.</strong></p>

<p align="center">
  Date-based versioning, JSON:API, idempotency and HTTP caching for Laravel,<br>
  with a typed TypeScript client and an API reference generated from your code.
</p>

<p align="center">
  <a href="https://github.com/fusion-stack/framework/actions/workflows/ci.yml"><img src="https://github.com/fusion-stack/framework/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-f4511e" alt="MIT license"></a>
  <img src="https://img.shields.io/badge/PHP-8.4%2B-7c3aed" alt="PHP 8.4+">
  <img src="https://img.shields.io/badge/Laravel-13-7c3aed" alt="Laravel 13">
</p>

<p align="center">
  <a href="https://fusion-stack.dev/tutorial/">Build your first API</a> ·
  <a href="https://fusion-stack.dev/getting-started/quickstart">Quickstart</a> ·
  <a href="https://fusion-stack.dev/reference/">Reference</a>
</p>

```sh
composer require fusion-stack/laravel
php artisan api:install
```

## Why Fusion Stack

- **Date-based versioning.** Change your API whenever you need to. Each client stays on the version it was built against, and small version change classes translate its requests and responses, so your controllers only ever see the latest shape.
- **JSON:API queries.** Includes, sparse fieldsets, filters, sorts and cursor pagination, allowed per endpoint. Anything else is a clear `400`, never a silent fallback.
- **API keys and scopes.** Hashed keys pinned to a version, Sanctum tokens, and `#[RequiresScope]` on each endpoint.
- **Safe retries and caching.** `Idempotency-Key` replays, ETags per version, `304 Not Modified`, and an opt-in response cache.
- **One error format.** A stable `code`, the field at fault and a request ID on every failure.
- **Generated, not hand-written.** An OpenAPI 3.1 document, an API reference with a version switcher and changelog, a typed TypeScript client with a Nuxt module, and MCP tools for AI agents.

## Contributing

This is the development monorepo, `fusion-stack/framework`. All issues and pull requests go here. PHP packages are split to read-only repos for Packagist on release.

| Path | Package |
| --- | --- |
| `packages/laravel` | `fusion-stack/laravel`, the core Composer package |
| `packages/laravel-rust` | `fusion-stack-laravel-rust`, the crate for Laravel for Rust |
| `packages/laravel-go` | `fusion-stack/laravel-go`, the module for Laravel Go (early: errors, request IDs, versioning, queries, caching, API keys, idempotency, rate limits, version usage and webhooks) |
| `spec` | The API format both server packages implement: error codes and HTTP conformance cases |
| `packages/sdk-ts` | `@fusion-stack/client`, the TypeScript runtime and generator |
| `packages/starter` | `fusion-stack/starter`, the API-only starter kit |
| `packages/starter-nuxt` | The full stack template: the starter kit as `api/`, a Nuxt app and the generated client |
| `packages/create` | `@fusion-stack/create`, which `npm create @fusion-stack` runs to create either kind of app |
| `docs` | The fusion-stack.dev docs site (VitePress) |
| `workbench/php`, `workbench/rust` | Playground apps for trying each server package by hand |

### Requirements

PHP 8.4+ with `mbstring`, `intl`, `bcmath` and `pdo_sqlite`, Composer 2, Node 22+, and Rust 1.99+ for the Rust crate.

### Getting started

```bash
composer install
npm install
composer check   # Pint, PHPStan and Pest
npm test
cargo clippy --workspace --all-targets -- -D warnings && cargo test --workspace
```

### Releasing

```bash
bin/release 0.2.0          # sets the versions, then commits and tags v0.2.0
git push origin main v0.2.0
```

Pushing the tag runs the release workflow: it checks the versions, runs CI, tags the read-only PHP repos (`fusion-stack/laravel`, `fusion-stack/mcp`, `fusion-stack/starter` and the `fusion-stack/starter-nuxt` template), which Packagist picks up, and publishes `@fusion-stack/client`, `@fusion-stack/nuxt` and `@fusion-stack/create` to npm with provenance. Every push to `main` also updates the read-only repos' `main` branches. The workflows need a `SPLIT_TOKEN` repository secret, which can push to the read-only repos. npm publishing uses trusted publishing: each npm package trusts `release.yml` in its settings, so no npm token is stored.

### Trying the package by hand

The `workbench/php/` directory is a Laravel 13 app, run by [Orchestra Testbench Workbench](https://packages.tools/workbench), with a small Customers and Orders API under `/v1` that uses the package.

```bash
composer serve   # resets and seeds the SQLite database, then serves on http://127.0.0.1:8000
```

Open `/` for a request console with example requests, or call the API directly:

```bash
curl -g 'http://127.0.0.1:8000/v1/orders?include=customer&fields[orders]=reference,status'
```

The Rust playground in `workbench/rust/` serves the same API with `fusion-stack-laravel-rust`:

```bash
cargo build -p fusion-stack-playground
APP_KEY="base64:$(head -c32 /dev/urandom | base64)" target/debug/fusion-stack-playground serve --port 8010
```

Both playgrounds must pass the shared conformance cases in `spec/conformance/`:

```bash
FUSION_STACK_CONFORMANCE_URL=http://127.0.0.1:8010 npm test -w spec
```

To work on the starter kit, install it against the local packages and use it like any Laravel app:

```bash
bin/starter-install
cd packages/starter && composer check && php artisan serve
```

`bin/starter-install` also links the kit as the full stack template's `api/`; `npm run dev --workspace @app/web` then serves the template's Nuxt app against it, with `API_URL` set to the kit's URL.

In an Amp orb, `amp orb services ensure` starts both playgrounds, the starter kit and its Nuxt app, and the docs site, and prints their portal URLs.

## License

Fusion Stack is open source software licensed under the [MIT license](LICENSE).
