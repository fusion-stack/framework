# 5. Authentication and scopes

Right now anyone who can reach the API can read every order and place new ones, as step 3 warned. In this step you say what each endpoint needs, give each program only the access it needs, and see how people signing in to the web app fit in.

Two questions decide whether a request may go ahead:

1. **Who is calling?** This is **authentication**. Programs send an **API key**, as you did in step 2. People using your web app sign in with their email and password, and get a **token**. Both are sent the same way: `Authorization: Bearer …`.
2. **What may they do?** Each key and token has **scopes**, permissions such as `orders:read`. Each endpoint says which scope it needs.

## Say which scope each endpoint needs

Add `#[RequiresScope]` to the controller's methods. The first time a scope is used, it also says what the scope is for, which the API reference shows:

::: code-group

```diff [api/app/Http/Controllers/OrderController.php]
 use App\Models\Order;
+use FusionStack\Laravel\Auth\RequiresScope;
 use FusionStack\Laravel\OpenApi\Endpoint;
 use Illuminate\Http\Resources\Json\AnonymousResourceCollection;

 final class OrderController
 {
+    #[RequiresScope('orders:read', 'Read orders.')]
     #[Endpoint('List orders', 'Orders, newest first.')]
     public function index(OrderQuery $query): AnonymousResourceCollection
     {
         return OrderResource::collection($query->paginate());
     }

+    #[RequiresScope('orders:read')]
     #[Endpoint('Get an order')]
     public function show(OrderQuery $query, string $order): OrderResource
     {
         return new OrderResource($query->find($order));
     }

+    #[RequiresScope('orders:write', 'Place orders.')]
     #[Endpoint('Place an order', 'New orders are pending until they are paid.')]
```

:::

An endpoint that needs a scope also needs a key or token, so ask again without one:

```sh
curl localhost:8000/v1/orders
```

```json
{
  "errors": [
    {
      "status": "401",
      "code": "unauthenticated",
      "title": "Unauthorized",
      "detail": "Authenticate to use this endpoint.",
      "meta": { "request_id": "req_01m8rgk2c5vbn3x8q7w4e6t9ya" }
    }
  ]
}
```

## Give a program only what it needs

Suppose a reporting tool reads your orders. It never places any, so give its key only `orders:read`:

```sh
php artisan api:key:create "Reporting" --scope=orders:read
```

```text
   INFO  Created API key 2. Copy it now: it is not stored and cannot be shown again.

  fs_live_…

  Scopes ......................................................... orders:read
```

Keep it in another variable, next to the `KEY` from step 2:

```sh
export REPORTING_KEY=fs_live_…
```

It can read orders. Here, the newest order's status:

```sh
curl -g "localhost:8000/v1/orders?fields[orders]=status&page[size]=1" -H "Authorization: Bearer $REPORTING_KEY"
```

```json
{
  "data": [{ "id": "1", "type": "orders", "attributes": { "status": "pending" } }],
  "links": { "first": "http://localhost:8000/v1/orders?…", "prev": null, "next": "http://localhost:8000/v1/orders?…" },
  "meta": { "page": { "size": 1 } }
}
```

But it cannot place one:

```sh
curl localhost:8000/v1/orders -H "Authorization: Bearer $REPORTING_KEY" -H "Content-Type: application/vnd.api+json" \
  -d '{"data":{"type":"orders","attributes":{"total_cents":2500,"currency":"GBP"},"relationships":{"team":{"data":{"type":"teams","id":"1"}}}}}'
```

```json
{
  "errors": [
    {
      "status": "403",
      "code": "insufficient_scope",
      "title": "Insufficient scope",
      "detail": "This request needs the [orders:write] scope.",
      "meta": { "required_scope": "orders:write", "request_id": "req_01m8rgm7d1q2w3e4r5t6y7u8i9" }
    }
  ]
}
```

`401` means "I do not know who you are", and `403` "I know, and you may not". `meta.required_scope` tells the developer of the reporting tool exactly what to ask you for.

If the key leaks, whoever has it can only read orders. Giving each program its own key with the fewest scopes it needs limits the damage, and lets you revoke one key without breaking the others.

Your own key from step 2 has every scope, `*`, so it can still place orders:

```sh
curl localhost:8000/v1/orders -H "Authorization: Bearer $KEY" -H "Content-Type: application/vnd.api+json" \
  -d '{"data":{"type":"orders","attributes":{"total_cents":2500,"currency":"GBP"},"relationships":{"team":{"data":{"type":"teams","id":"1"}}}}}'
```

```json
{
  "data": {
    "id": "8",
    "type": "orders",
    "attributes": { "status": "pending", "total_cents": 2500, "currency": "GBP", "created_at": "2026-12-01T10:30:12.000000Z" }
  }
}
```

## People: sign-in tokens

API keys are for programs, created by you. People using your web app sign in instead: the app sends their email and password to `POST /v1/tokens`, and gets a token back. This is what the sign-in page of the web app from step 2 does. Try it yourself:

```sh
curl localhost:8000/v1/tokens -H "Content-Type: application/vnd.api+json" \
  -d '{"data":{"type":"tokens","attributes":{"email":"test@example.com","password":"password","name":"curl"}}}'
```

```json
{
  "data": {
    "id": "…",
    "type": "tokens",
    "attributes": {
      "name": "curl",
      "abilities": ["*"],
      "plain_text_token": "…",
      "created_at": "2026-12-01T10:30:14.000000Z"
    }
  }
}
```

`plain_text_token` is sent like a key, and `abilities` are its scopes. Without `scopes` in the request, a token has every scope: it acts for the person, and can do what they can. The tokens are [Laravel Sanctum](https://laravel.com/docs/sanctum) tokens. Fusion Stack treats keys and tokens alike, so your endpoints and scopes work for both.

::: tip Scopes and records
Scopes say what a caller may do with orders in general. Whether a person may see *this* order, such as only their own team's, is a different question, which Laravel's policies answer. The [authentication guide](../features/authentication) shows both together.
:::

::: details Every request now gets a 401, even with $KEY
Check that `$KEY` is still set in this terminal: `echo $KEY` should print your key. If the terminal was closed, run `export KEY=…` again, or create a new key as in step 2.
:::

::: details A request gets a 403 the key should not get
A key's scopes are set when it is created, and `api:key:create` lists them. Create a new key with the scopes it needs. To stop the old one working, revoke it by the number `api:key:create` showed, here 2:

```sh
php artisan tinker --execute="FusionStack\Laravel\Auth\ApiKey::find(2)?->revoke();"
```
:::

## Test it

The tests now need keys too. Update `tests/Feature/OrderTest.php`: each request gets a key with the scope it needs, and a new test checks the scopes are enforced:

::: code-group
<<< @/tutorial/code/5/OrderTest.php{69-81} [api/tests/Feature/OrderTest.php]
:::

```sh
composer check
```

```text
Tests: … passed (… assertions)
```

Next: a custom action, which is being written.
