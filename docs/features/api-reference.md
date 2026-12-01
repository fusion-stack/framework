# OpenAPI and the API reference

Fusion Stack writes an [OpenAPI 3.1](https://spec.openapis.org/oas/v3.1.0) document of your API from the code itself: routes, resources, queries, form requests, scopes and error codes. Nothing is written by hand, so it cannot drift from what the API does. The same document drives the API reference at `/docs`, the generated TypeScript client and the MCP tools.

## What it reads

| From | It documents |
| --- | --- |
| Routes in the `fusion-stack` middleware group | Paths and methods |
| `#[Endpoint]` on an action | Its summary, description and tags |
| The returned `JsonApiResource` | The response's attributes and relationships, typed from the database columns and the model's casts |
| The action's `ApiQuery` | `include`, `fields`, `filter`, `sort` and `page`, as the query allows |
| The form request's rules | The request body |
| `#[RequiresScope]` | The scopes each endpoint needs |
| Error code enums with `#[Description]` | Every error code clients may get |
| The model's factory | Examples |

Describe an action with `#[Endpoint]`, and leave one out with `hidden: true`:

```php
#[Endpoint('Cancel an order', 'Only pending and paid orders can be cancelled; others get a 409 order_not_cancellable.')]
public function cancel(Order $order): OrderResource { ... }

#[Endpoint(hidden: true)]
public function internalStats() { ... }
```

On a closure route, put it on the closure: `Route::get('ping', #[Endpoint('Ping')] fn () => [])`.

## Field descriptions

Describe the fields of a resource, form request or query with `#[Describe]` on the class, one per field:

```php
#[Describe('status', 'Where the order is in fulfilment.', values: [
    'pending' => 'Placed, awaiting payment',
    'paid' => 'Paid, not yet shipped',
])]
#[Describe('total_cents', 'The order total in the smallest unit of the currency.')]
final class OrderResource extends JsonApiResource { ... }
```

Or return them from a `describe()` method, which can also give an example:

```php
public function describe(): array
{
    return [
        'name' => ['description' => "The team's display name.", 'example' => 'Acme Ltd'],
        'plan' => 'The subscription plan. Defaults to free.',
    ];
}
```

Name fields as the latest version does. Older versions' documents show them under their old names, through the same [version changes](../concepts/versioning) responses go through.

## Examples

Response examples are made from the model's factory, so they look like real data. Faker is seeded while they are made, so the document is the same every time it is generated, and a diff of `openapi.json` only shows real changes.

## Error codes

The package's error codes are documented for you. List your own enums in `openapi.error_codes`, and explain each case with `#[Description]`:

```php
// config/api.php
'openapi' => [
    'error_codes' => [\App\Api\ErrorCode::class],
],
```

```php
#[Description('The order has shipped or was already cancelled, so it cannot be cancelled.')]
case OrderNotCancellable = 'order_not_cancellable';
```

## Generating the document

```sh
php artisan api:openapi --output=openapi.json                           # the latest version
php artisan api:openapi --api-version=2026-06-01 --output=openapi.json  # as that version sees it
```

Commit `openapi.json` with the change that alters it, so a pull request shows exactly what changed for clients. The starter kit's CI fails when it is out of date. `openapi.title`, `openapi.description` and `openapi.servers` set the document's info; they default to `app.name` and `app.url`.

## The API reference

`/docs` shows the document with [Scalar](https://scalar.com), with a switcher between the released versions that are not retired, the latest first. Deprecated versions show their sunset date. `/docs/changelog` lists the changes in each version.

```php
// config/api.php
'docs' => [
    'enabled' => true,
    'path' => 'docs',
    'middleware' => [],          // public; ['web', 'auth'] for a private API
    'renderer' => 'scalar',      // or 'redoc'
    'scalar' => ['config' => ['theme' => 'purple']],
    'lint' => 'warn',
],
```

`php artisan api:changelog` writes the same changelog as Markdown, from the descriptions of the version changes.

## Docs linting

Under deadline pressure, descriptions are the first thing to go. `api:docs:lint` lists every endpoint, field, filter, error code and scope without one:

```sh
php artisan api:docs:lint
```

```text
   WARN  13 items have no description. Run with --fail, or set api.docs.lint to fail, to fail CI.
```

Run it with `--fail` in CI, or set `docs.lint` to `fail`, so the API reference stays complete. The starter kit does both.
