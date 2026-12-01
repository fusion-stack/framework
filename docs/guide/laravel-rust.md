# Laravel for Rust

[`fusion-stack-laravel-rust`](https://crates.io/crates/fusion-stack-laravel-rust) brings Fusion Stack to [Laravel for Rust](https://laravel.com/rust/docs). It sends exactly what the PHP package sends: the same error documents, headers and version handling. `@fusion-stack/client`, `@fusion-stack/nuxt` and everything else that talks HTTP work unchanged against either backend.

Both packages are checked against the same HTTP conformance cases on every change, so they cannot drift apart.

```sh
cargo add fusion-stack-laravel-rust
```

The library is named `fusion_stack`. It needs Rust 1.99 or newer and `laravel-rust` 0.1.2 or a later 0.1 release.

## What it covers

| Feature | PHP | Rust |
| --- | --- | --- |
| [Error format](../reference/errors) and error codes | ✓ | ✓ |
| [Request IDs](../reference/http#every-response) | ✓ | ✓ |
| [Date-based versioning](../concepts/versioning) and [version changes](../reference/version-changes) | ✓ | ✓ |
| Deprecation, sunsets and brownouts | ✓ | ✓ |
| [JSON:API queries](../reference/queries): include, fields, filter, sort, page | ✓ | ✓ |
| [Idempotency](../concepts/idempotency) | ✓ | ✓ |
| [Caching](../concepts/caching) and the response cache | ✓ | ✓ |
| [API keys and scopes](../concepts/authentication) | ✓ | ✓ |
| [Rate limit](../concepts/rate-limiting) tiers and headers | ✓ | ✓ |
| [Webhooks](../concepts/webhooks) | ✓ | ✓ |
| [OpenAPI and the API reference](../concepts/api-reference) | ✓ | ✓ |
| [Console commands](../reference/commands) and [testing helpers](../reference/testing) | ✓ | ✓ |

Queries, API keys, version usage, webhooks and the database-backed commands need the crate's `database` feature. The [Laravel for Rust reference](../reference/rust/) covers every part of the crate.

## Setup

`FusionStack` is both a service provider and middleware. The provider renders every error as a JSON:API error document; the middleware adds request IDs and versioning to the routes it wraps.

```rust
use std::sync::Arc;

use fusion_stack::versioning::Versions;
use fusion_stack::{Config, FusionStack};
use laravel::prelude::*;

let api = FusionStack::new(
    Config::new().versions(
        Versions::new("2026-11-30")
            .version("2026-06-01", vec![])
            .version("2026-11-30", vec![Arc::new(RenameCustomerNameToFullName)]),
    ),
);

Application::configure()
    .with_providers({
        let api = api.clone();
        move |providers| {
            providers.add(api);
        }
    })
    .with_routing(move |routing, _| {
        let api = api.clone();
        routing.api(move |route| {
            route.prefix("/v1").middleware(api).group(|route| {
                route.get("/customers/{customer}", customers::show);
            });
        });
    });
```

`Config` mirrors `config/api.php`:

| Method | PHP config key | Default |
| --- | --- | --- |
| `request_ids(bool)` | `api.request_id.enabled` | `true` |
| `error_paths([...])` | `api.errors.paths` | `["*"]`: every path |
| `versions(Versions)` | `api.versions` | Versioning off |

`Versions` has the same settings as `api.versions`: `default_version`, `version` (one per release, with its changes), `retired`, `keep`, `deprecated`, `changelog_url` and `upgrade_guide_url`.

## Errors

Return an `ApiError` with `into_error()`. The builder methods match the PHP `ApiException`:

```rust
use fusion_stack::errors::{ApiError, ApiErrorCode};

async fn cancel(request: Request) -> laravel::Result<Response> {
    // ...
    Err(ApiError::new(ApiErrorCode::Conflict, "Only pending and paid orders can be cancelled.")
        .pointer("/data/attributes/status")
        .meta("status", "shipped")
        .into_error())
}
```

```json
{
  "errors": [
    {
      "status": "409",
      "code": "conflict",
      "title": "Conflict",
      "detail": "Only pending and paid orders can be cancelled.",
      "source": { "pointer": "/data/attributes/status" },
      "meta": { "status": "shipped", "request_id": "req_01m8rqk3gyc6efkra6dzkkyf61" }
    }
  ]
}
```

`ApiErrorCode` has every code in the [error code reference](../reference/errors), with the same statuses and titles. For your own codes, implement the `ErrorCode` trait on an enum. The framework's own errors are converted too: validation failures from the `Validate` derive become `validation_failed` with a pointer per field, unknown routes `not_found`, wrong methods `method_not_allowed`, and, with the `database` feature, a missing model `not_found` without naming the model.

Use `?` with `into_error()`: `ApiError` has no `From` conversion, because the framework already converts every error type into its own.

## Versioning

Version changes work as in PHP: handlers only ever see the latest shape, and each change upgrades older requests and downgrades responses for clients on older versions. A change is a type implementing `VersionChange`:

```rust
use fusion_stack::versioning::{VersionChange, document};
use serde_json::{Map, Value};

pub struct RenameCustomerNameToFullName;

impl VersionChange for RenameCustomerNameToFullName {
    fn description(&self) -> &str {
        "customer.name renamed to customer.full_name"
    }

    fn resources(&self) -> &[&'static str] {
        &["customers"]
    }

    fn transform_request(&self, payload: &mut Map<String, Value>) {
        let mut body = Value::Object(std::mem::take(payload));
        document::rename_attribute(&mut body, self.resources(), "name", "full_name");
        if let Value::Object(map) = body {
            *payload = map;
        }
    }

    fn transform_response(&self, document: &mut Value) {
        document::rename_attribute(document, self.resources(), "full_name", "name");
    }
}
```

PHP names routes by their Laravel route name; Laravel for Rust routes have no names, so here a route is named by its method and URI pattern, such as `GET /v1/orders/{order}/summary`, and `*` matches anything. Besides the transforms, a change can declare:

| Method | Effect on older versions | PHP equivalent |
| --- | --- | --- |
| `added_routes()` | `404` | `$addedRoutes` |
| `removed_routes()` | Still served; this version and newer get `404` | `$removedRoutes` |
| `unavailable_to_older_versions()` | `410 endpoint_unavailable_for_version` | `$unavailableToOlderVersions` |
| `legacy_handlers()` | Served by a frozen handler, wrapped with `legacy()` | `$legacyControllers` |

The `document` module has the helpers `types`, `map_attributes`, `rename_key`, `rename_attribute`, `remove_attribute` and `add_attribute`.

### Deprecation and retirement

```rust
use fusion_stack::versioning::{Deprecated, Versions};

Versions::new("2026-11-30")
    .version("2026-06-01", vec![])
    .version("2026-11-30", vec![/* ... */])
    .deprecated(
        "2026-06-01",
        Deprecated::new()
            .sunset("2027-06-01")
            .brownout("2027-05-04 14:00", "2027-05-04 15:00"),
    )
    .retired("2025-01-01")
    .changelog_url("https://example.com/changelog")
    .upgrade_guide_url("https://example.com/upgrade");
```

Deprecated versions get the `Deprecation`, `Sunset` and `Link` headers. During a brownout they get `410 api_version_brownout` with `Retry-After`, and after the sunset or once retired, `410 api_version_retired`. As in PHP, versions older than the newest two are deprecated automatically; change that with `keep()`.

## The playground

The monorepo's `workbench/rust` app serves the same Customers and Orders API as the PHP playground with this crate. See the [contributing guide](https://github.com/fusion-stack/framework#trying-the-package-by-hand) to run it.
