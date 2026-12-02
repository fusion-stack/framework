# Add Fusion Stack to an existing app

Fusion Stack is a Composer package, so it fits into the Laravel app you already have. It only changes routes you put in its `fusion-stack` middleware group: your web pages, your existing API routes and your authentication carry on as they are. You can then move endpoints over one at a time.

This guide adds a versioned, documented `users` endpoint to a typical app: one that serves web pages and has an API set up with Laravel's `install:api`, which uses Sanctum. You need Laravel 13 and PHP 8.4+.

::: tip Try it on a fresh app first
To follow along without touching your own app, create one like it:

```sh
composer create-project laravel/laravel my-app
cd my-app
php artisan install:api --no-interaction
```

:::

<!-- test: project my-app -->

## 1. Install the package

```sh
composer require fusion-stack/laravel
php artisan api:install
```

```text
config/api.php … published
routes/api.php … exists, add the fusion-stack middleware
bootstrap/app.php … API routes already registered
```

`api:install` changes as little as it can:

- It publishes `config/api.php`, with JSON:API error rendering limited to your API's paths (`errors.paths` is `['api/*']`), so web pages keep Laravel's error pages.
- It leaves an existing `routes/api.php` alone. Without one, it creates it and registers it in `bootstrap/app.php`, as `install:api` would.
- It offers to run the package's migrations, for API keys, version usage and webhooks. They only add tables of their own.
- It asks whether to install the [MCP server](../guide/mcp). You can add it later.

## 2. Add a `v1` group

Fusion Stack's features come from the `fusion-stack` middleware group: request IDs, API keys and scopes, rate limits, idempotency, HTTP caching, versioning, JSON:API errors and the API reference. Put the endpoints that should have them in a group under `v1`, next to your existing routes:

::: code-group
```diff [routes/api.php]
 <?php

+use App\Http\Controllers\Api\UserController;
 use Illuminate\Http\Request;
 use Illuminate\Support\Facades\Route;

 Route::get('/user', function (Request $request) {
     return $request->user();
 })->middleware('auth:sanctum');
+
+Route::prefix('v1')->middleware('fusion-stack')->group(function (): void {
+    Route::get('users', [UserController::class, 'index'])->name('users.index');
+});
```
:::

`/api/user` works exactly as before. The group has its own rate limiter, so do not add Laravel's `throttle` middleware to it as well. The [middleware reference](../reference/attributes#middleware) lists what the group runs, in order.

## 3. Write the endpoint

An endpoint has three parts: a resource that says what clients see, a query that says what they may filter and sort by, and a controller action.

::: code-group
<<< @/getting-started/code/existing-app/UserResource.php [app/Http/Resources/UserResource.php]
:::

The resource lists only `name` and `created_at`, so the users' emails and passwords never reach the API. `#[Describe]` documents each field in the API reference.

::: code-group
<<< @/getting-started/code/existing-app/UserQuery.php [app/Http/Queries/UserQuery.php]
:::

Clients may sort by `name` or `created_at`, and get a `400` for anything else. The [queries reference](../reference/queries) covers includes, filters and pagination.

::: code-group
<<< @/getting-started/code/existing-app/UserController.php [app/Http/Controllers/Api/UserController.php]
:::

`#[RequiresScope]` lets only clients with the `users:read` scope in. Others get a `401` or `403`. `#[Endpoint]` names it in the reference.

Give your app some users to list, if it has none, and start it:

```sh
php artisan tinker --execute 'App\Models\User::factory(3)->create();'
```

<!-- test: background http://localhost:8000/up -->
```sh
php artisan serve
```

## 4. Call it with an API key

API keys are for other systems that call your API, such as a partner's integration or a reporting job. Create one with the scope the endpoint needs:

```sh
php artisan api:key:create "Reporting" --scope=users:read
```

```text
INFO Created API key 1. Copy it now: it is not stored and cannot be shown again.
fs_live_…
Scopes … users:read
```

```sh
export KEY=fs_live_…
curl -g "localhost:8000/api/v1/users?page[size]=2&sort=-created_at" -H "Authorization: Bearer $KEY"
```

<!-- test: shape -->
```json
{
  "data": [
    { "id": "3", "type": "users", "attributes": { "name": "Leann Williamson", "created_at": "2026-12-01T12:09:51.000000Z" } },
    { "id": "2", "type": "users", "attributes": { "name": "Catharine Hauck", "created_at": "2026-12-01T12:09:51.000000Z" } }
  ],
  "links": {
    "first": "http://localhost:8000/api/v1/users?sort=-created_at&page%5Bsize%5D=2",
    "prev": null,
    "next": "http://localhost:8000/api/v1/users?sort=-created_at&page%5Bsize%5D=2&page%5Bafter%5D=eyJ…"
  },
  "meta": { "page": { "size": 2 } }
}
```

Without the key, the response is a JSON:API error with a stable `code`, as every error under `/api` now is:

```sh
curl localhost:8000/api/v1/users
```

```json
{
  "errors": [
    {
      "status": "401",
      "code": "unauthenticated",
      "title": "Unauthorized",
      "detail": "Authenticate to use this endpoint.",
      "meta": { "request_id": "req_01m8rr5vkt88hgpgfjxgdrpb10" }
    }
  ]
}
```

The API reference at `http://localhost:8000/docs` now documents the endpoint, its sort options, scope and errors.

## 5. Keep your existing authentication

The `fusion-stack` group tries the guards in `api.auth.guards` in order: API keys first, then `sanctum`. So your users' Sanctum tokens work too, and a token's abilities are its scopes. Give the `User` model Sanctum's `HasApiTokens` trait, if it does not have it yet:

::: code-group
```diff [app/Models/User.php]
 use Illuminate\Notifications\Notifiable;
+use Laravel\Sanctum\HasApiTokens;
```
:::

::: code-group
```diff [app/Models/User.php]
-    use HasFactory, Notifiable;
+    use HasApiTokens, HasFactory, Notifiable;
```
:::

Then a token with the `users:read` ability can list users, and one without it gets a `403`:

```sh
export TOKEN=$(php artisan tinker --execute 'echo App\Models\User::first()->createToken("cli", ["users:read"])->plainTextToken;')
curl -s -o /dev/null -w '%{http_code}\n' localhost:8000/api/v1/users -H "Authorization: Bearer $TOKEN"
```

```text
200
```

```sh
export TOKEN=$(php artisan tinker --execute 'echo App\Models\User::first()->createToken("cli", ["posts:read"])->plainTextToken;')
curl localhost:8000/api/v1/users -H "Authorization: Bearer $TOKEN"
```

```json
{
  "errors": [
    {
      "status": "403",
      "code": "insufficient_scope",
      "title": "Insufficient scope",
      "detail": "This request needs the [users:read] scope.",
      "meta": { "required_scope": "users:read", "request_id": "req_01m8rr6bnh2exfheb46t74s916" }
    }
  ]
}
```

A first-party single-page app signed in with Sanctum's cookies has every scope, as Sanctum's `tokenCan()` does. Inside the group, `$request->user()` is whoever authenticated: a `User` for Sanctum, an `ApiKey` for an API key.

Other guards, such as Passport or your own, work the same way: add them to `api.auth.guards`, and say which of the user's attributes hold its scopes in `api.auth.attributes`. See [`auth`](../reference/configuration#auth).

## 6. Check your web pages are unchanged

Errors outside `/api` still get Laravel's own pages:

```sh
curl -s -o /dev/null -w '%{http_code} %{content_type}\n' localhost:8000/missing
curl -s -o /dev/null -w '%{http_code} %{content_type}\n' localhost:8000/api/v1/missing
```

```text
404 text/html; charset=utf-8
404 application/vnd.api+json
```

If your API lives somewhere other than `/api`, set [`errors.paths`](../reference/configuration#errors) to match it.

## 7. Move existing endpoints over

There is no need to move everything at once. For each endpoint:

1. Add its `v1` version to the group, returning a resource. Clients see a different document from your old one: [JSON:API](../concepts/json-api), with errors in one format and rate limit and caching headers.
2. Test it with the [testing helpers](../reference/testing).
3. Move clients over, then remove the old route once nobody calls it.

Keep old routes outside the group until then, so clients that rely on their format keep working.

## 8. Turn on versioning when you need it

Versioning is off, so clients need no `Api-Version` header and every request gets the current API. Turn it on before your first breaking change, with today's date as the baseline:

::: code-group
```diff [config/api.php]
     'versions' => [
-        'enabled' => false,
+        'enabled' => true,

-        'latest' => null,
+        'latest' => '2026-12-01',
```
:::

```sh
php artisan api:version:list
```

```text
| Version | Status | Changes | Description |
| 2026-12-01 | latest, default | 0 | |
```

Every client gets the baseline, and new API keys are pinned to it. When you make a breaking change, describe it with `php artisan api:version:make` and release it with `php artisan api:version:release`. Clients without a pinned version, such as API keys created while versioning was off, stay on the baseline. [Versioning](../concepts/versioning) explains how.

## Next steps

- [Reference](../reference/): every option, attribute and command.
- [Concepts](../concepts/versioning): versioning, JSON:API, caching and idempotency.
- [Build your first API](../tutorial/): the whole workflow on a new app, from the first resource to deploying.
