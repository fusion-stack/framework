# Fusion Stack monorepo

Always write the full name "Fusion Stack", never just "Fusion".

## Layout

- `packages/laravel/` is the core Composer package `fusion-stack/laravel` (namespace `FusionStack\Laravel\`, tests in `packages/laravel/tests`). It is split to a read-only repo on release, so it must not depend on anything else in the monorepo.
- `workbench/` is the playground: a Testbench Workbench app with an example API under `/v1` that uses the package. Package tests do not load it.
- `packages/sdk-ts/` is `@fusion-stack/client` (strict TypeScript, Vitest). `docs/` is the VitePress site. Both are npm workspaces.
- Later packages from the spec (`packages/nuxt`, `packages/mcp`, `packages/starter`) are added in their build phases.

## Commands

Run from the repository root.

- `composer test` runs Pest; `composer analyse` runs PHPStan (level max); `composer lint` checks Pint style and `composer format` fixes it. `composer check` runs all three.
- `composer build` recreates and seeds the playground SQLite database; `composer serve` builds and serves it.
- `vendor/bin/testbench <command>` runs artisan commands against the playground app, e.g. `vendor/bin/testbench route:list` or `vendor/bin/testbench api:version:list`. The playground sets its versions in `WorkbenchServiceProvider`, not a config file, so `api:version:make` and `api:version:release` (which edit `config/api.php`) are exercised by tests instead.
- `npm run typecheck`, `npm test` and `npm run build` cover the JS workspaces.

## Conventions

- PHP 8.4+, Laravel 13.x, Pest 5. Dependencies are resolved against PHP 8.4.1 (`config.platform.php`), so do not use syntax or packages that need PHP 8.5 or newer. CI runs PHP 8.4, 8.5 and 8.6.
- MIT licensed. Each split package carries its own `LICENSE` copy.
- Every PHP file declares `strict_types`. Pint enforces it.
- When a package feature lands, add or update a playground route so it can be tried by hand.

## Amp orbs

`.amp/services.yaml` declares two services: `playground` (port 8000, request console at `/`) and `docs`. Run `amp orb services ensure` to start them. Restarting `playground` reseeds its database. Inside the orb, call the API directly with `curl -g localhost:8000/v1/orders` (`-g` stops curl treating `[` in query strings as a glob).
