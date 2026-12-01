# Authentication and scopes

Every request to a route in the `fusion-stack` middleware group is matched to a **client**: whoever is calling, whether an API key, a Sanctum token or a user from your own guard. The client decides which **scopes** the request has, which API version it is pinned to and which rate limit applies.

## API keys

API keys are for servers and integrations. They are built in: there is nothing to install.

```sh
php artisan api:key:create "Billing service" \
  --scope=orders:read --scope=orders:write
```

```text
   INFO  Created API key 1. Copy it now: it is not stored and cannot be shown again.

  fs_live_…

  Scopes ............................................. orders:read, orders:write
```

Clients send it as a bearer token:

```sh
curl localhost:8000/v1/orders -H "Authorization: Bearer fs_live_…"
```

- Keys start with `fs_live_`, or `fs_test_` with `--test`, so they are easy to recognise in logs and secret scanners.
- Only a SHA-256 hash of the key is stored. Lost keys cannot be shown again: create a new one.
- When versioning is on, a new key is pinned to the latest version, or the one `--pin` gives. `php artisan api:key:pin 1 2027-01-15.atlas` moves it when its owner upgrades.
- `last_used_at` is updated at most once a minute, and `$key->revoke()` stops a key working at once.

In code, `ApiKey::issue()` creates a key and returns it with its plain-text value, for a settings page where your users create their own:

```php
[$key, $plain] = ApiKey::issue('Zapier', ['orders:read'], attributes: ['owner_id' => $team->id, 'owner_type' => Team::class]);
```

## Sanctum tokens

Your own apps, such as a Nuxt frontend or a mobile app, sign users in and use [Laravel Sanctum](https://laravel.com/docs/sanctum) tokens. The starter kit has a `POST /v1/tokens` endpoint that does this. A token's abilities are its scopes:

```php
$token = $user->createToken('mobile', ['orders:read', 'orders:write'])->plainTextToken;
```

A user signed in with Sanctum's cookie authentication, as a first-party single-page app is, has every scope, as Sanctum's own `tokenCan()` does.

## Scopes

A scope is a permission, such as `orders:read`. Declare what each endpoint needs with `#[RequiresScope]`, on the controller or an action. The description documents the scope in the API reference:

```php
#[RequiresScope('orders:read', 'Read orders.')]
final class OrderController
{
    public function index(OrderQuery $query) { ... }

    // Needs orders:read from the class, and orders:write.
    #[RequiresScope('orders:write', 'Change orders, such as cancelling them.')]
    public function cancel(Order $order) { ... }
}
```

For closures and routes without a controller, use the `scope` middleware: `->middleware('scope:reports:read,reports:export')`.

A guest gets a `401 unauthenticated`. A client without the scope gets a `403` that names it:

```json
{
  "errors": [
    {
      "status": "403",
      "code": "insufficient_scope",
      "title": "Insufficient scope",
      "detail": "This request needs the [orders:write] scope.",
      "meta": {
        "required_scope": "orders:write",
        "request_id": "req_01m8rcp01y8x0kxsc0d2vc0cv4"
      }
    }
  ]
}
```

Granted scopes may use wildcards: `orders:*` covers every `orders:` scope, and `*` covers every scope.

Scopes say what kind of thing a client may do, not which records. To limit a client to its own data, scope the query: see [limiting what a caller sees](../concepts/json-api#limiting-what-a-caller-sees).

## Other guards

Requests are tried against the guards in `api.auth.guards`, in order. The first that authenticates the request wins. Guards your app does not define are skipped, so `sanctum` costs nothing without Sanctum installed.

```php
// config/api.php
'auth' => [
    'guards' => ['api_key', 'sanctum', 'firebase'],
    // Where scopes, the pinned version and the rate limit tier come from, for guards without
    // their own resolver: attributes of the user, or claims of a token.
    'attributes' => [
        'scopes' => 'api_scopes',
        'version' => 'api_version',
        'rate_limit_tier' => 'api_rate_limit_tier',
    ],
],
```

Any Laravel guard works. For example, Firebase ID tokens with [`kreait/laravel-firebase`](https://github.com/kreait/laravel-firebase), whose custom claims carry the scopes:

```php
// AppServiceProvider::boot()
Auth::viaRequest('firebase', function (Request $request): ?GenericUser {
    $token = $request->bearerToken();

    if ($token === null) {
        return null;
    }

    $claims = app(\Kreait\Firebase\Contract\Auth::class)->verifyIdToken($token)->claims()->all();

    return new GenericUser(['id' => $claims['sub'], ...$claims]);
});
```

```php
// config/auth.php
'guards' => ['firebase' => ['driver' => 'firebase']],
```

When reading attributes is not enough, implement `ClientResolver` and register it for the guard in `api.auth.resolvers`:

```php
final class TeamMemberResolver implements ClientResolver
{
    public function resolve(Authenticatable $user, string $guard): ApiClient
    {
        return new ApiClient(
            id: "member:{$user->getAuthIdentifier()}",
            scopes: $user->role->scopes(),
            version: $user->team->api_version,
            rateLimitTier: $user->team->plan,
        );
    }
}
```

## The client in your code

`ApiClient::current($request)` returns the request's client, or null for a guest:

```php
$client = ApiClient::current($request);

$client?->id;                     // "api_key:1"
$client?->hasScope('orders:write');
```

`$request->user()` is still the authenticated user or key, from whichever guard matched.
