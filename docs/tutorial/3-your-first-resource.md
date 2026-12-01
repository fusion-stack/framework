# 3. Your first resource

In this step you add **orders**: a team places an order, for an amount in a currency, and it moves from pending to paid to shipped. By the end, the API can place, list and fetch orders, rejects invalid ones, and has tests that prove it.

An endpoint in Fusion Stack is built from a few small classes. Each does one job:

| Class | Its job |
| --- | --- |
| Model | An order in the database, with Laravel's [Eloquent](https://laravel.com/docs/eloquent). |
| Resource | What clients see of an order. |
| Query | What clients may ask for: filters, sorts and related resources. |
| Form request | What clients may send, and what is valid. |
| Controller | Ties them together, one method per endpoint. |

Run the commands in your second terminal, in the `api` folder. Keep `npm run dev` running in the first.

## The table and the model

Ask Laravel for the model, with `-m` for a migration and `-f` for a factory:

```sh
php artisan make:model Order -mf
```

```text
INFO Model [app/Models/Order.php] created successfully.
INFO Factory [database/factories/OrderFactory.php] created successfully.
INFO Migration [database/migrations/…_create_orders_table.php] created successfully.
```

A **migration** creates or changes a table. Its name starts with the date and time you created it, so yours differs from the one below. Replace its contents with:

::: code-group
<<< @/tutorial/code/3/create_orders_table.php [api/database/migrations/…_create_orders_table.php]
:::

Each order belongs to a team, through `team_id`. Amounts are stored as whole numbers in the smallest unit of the currency, such as pence for pounds: £25.00 is `2500`. Decimal amounts suffer rounding errors, and whole numbers do not.

The model is how your code reads and writes orders:

::: code-group
<<< @/tutorial/code/3/Order.php [api/app/Models/Order.php]
:::

`#[Fillable]` lists the columns that may be set in bulk, as the controller does below. New orders are `pending`.

A **factory** makes orders with made-up values, for tests and for the examples in the API reference:

::: code-group
<<< @/tutorial/code/3/OrderFactory.php [api/database/factories/OrderFactory.php]
:::

Now create the table:

```sh
php artisan migrate
```

```text
INFO Running migrations.
…_create_orders_table … DONE
```

## What clients see

The **resource** lists the attributes and relationships of an order that clients see. Anything else on the model, such as `team_id` or `updated_at`, stays private. `#[Describe]` explains each one in the API reference:

::: code-group
<<< @/tutorial/code/3/OrderResource.php [api/app/Http/Resources/OrderResource.php]
:::

## What clients may ask for

The **query** turns the request's query string into a database query. For now it says only which fields exist and that the newest orders come first. In step 4 you let clients filter and sort.

::: code-group
<<< @/tutorial/code/3/OrderQuery.php [api/app/Http/Queries/OrderQuery.php]
:::

## What clients may send

The **form request** checks a new order before your code sees it. If any rule fails, the client gets a `422` error that says which field is wrong, and the controller never runs. Its rules are also the request body's schema in the API reference, and `describe()` explains each field there.

::: code-group
<<< @/tutorial/code/3/StoreOrderRequest.php [api/app/Http/Requests/StoreOrderRequest.php]
:::

The rules follow the JSON:API format: the order's values are under `data.attributes`, and the team under `data.relationships`.

## The endpoints

The **controller** has one method per endpoint. `#[Endpoint]` gives each a summary and a description for the API reference.

::: code-group
<<< @/tutorial/code/3/OrderController.php [api/app/Http/Controllers/OrderController.php]
:::

Each method takes the class it needs, and Laravel provides it. `index` and `show` take the query, so a client's `?sort=` or `?include=` is checked before the database is asked. `store` takes the form request, so the order is valid by the time it runs.

Last, the **routes** connect URLs to the controller. Add the orders line to `routes/api.php`, inside the `v1` group:

::: code-group
<<< @/tutorial/code/3/api.php{3,33} [api/routes/api.php]
:::

`apiResource` creates the three routes: `GET /v1/orders`, `GET /v1/orders/{order}` and `POST /v1/orders`. Routes in the `fusion-stack` group get the request IDs, errors and the rest of Fusion Stack's behaviour you saw in step 2.

## Try it

Place an order for team 1, for £25.00:

```sh
curl localhost:8000/v1/orders -H "Content-Type: application/vnd.api+json" \
  -d '{"data":{"type":"orders","attributes":{"total_cents":2500,"currency":"GBP"},"relationships":{"team":{"data":{"type":"teams","id":"1"}}}}}'
```

```json
{
  "data": {
    "id": "1",
    "type": "orders",
    "attributes": { "status": "pending", "total_cents": 2500, "currency": "GBP", "created_at": "2026-12-01T10:15:02.000000Z" }
  }
}
```

`-d` sends the body, which makes it a `POST`. `application/vnd.api+json` is JSON:API's content type.

::: warning Anyone can place an order
You did not send your key, and the order was placed anyway. The orders endpoints do not yet say which scope they need, so they need none. You fix that in step 5.
:::

Fetch it by its ID:

```sh
curl localhost:8000/v1/orders/1
```

```json
{
  "data": {
    "id": "1",
    "type": "orders",
    "attributes": { "status": "pending", "total_cents": 2500, "currency": "GBP", "created_at": "2026-12-01T10:15:02.000000Z" }
  }
}
```

Now try an order in yen, which the shop does not take:

```sh
curl localhost:8000/v1/orders -H "Content-Type: application/vnd.api+json" \
  -d '{"data":{"type":"orders","attributes":{"total_cents":2500,"currency":"JPY"},"relationships":{"team":{"data":{"type":"teams","id":"1"}}}}}'
```

```json
{
  "errors": [
    {
      "status": "422",
      "code": "validation_failed",
      "title": "Validation failed",
      "detail": "This field is invalid.",
      "source": { "pointer": "/data/attributes/currency" },
      "meta": { "request_id": "req_01m8rc4m2a8wz1tqk3v6d9x7hb" }
    }
  ]
}
```

`source.pointer` says which field is wrong, so a form can show the message next to it.

Open `http://localhost:8000/docs` in your browser: the three orders endpoints are there, with your descriptions, the request body's schema, and examples made by your factory.

::: details The command fails with "Class not found"
A file is in the wrong folder, or its `namespace` line does not match its folder. Compare the path shown above each file with yours.
:::

::: details A request returns a 500 error
Laravel writes the full error to `storage/logs/laravel.log`, in the `api` folder. Its last lines say what went wrong, and the file and line where it happened. Most often a column name in the migration and the model differ, or `php artisan migrate` was not run.
:::

::: details The order is placed for a team that does not exist
It is not: `exists:teams,id` in the form request rejects it with a `422`, pointing at `/data/relationships/team/data/id`. Check that you are sending the ID of a team in the list from step 2.
:::

## Test it

Trying requests by hand shows the endpoints work today. **Tests** check that they keep working, every time you change something. The project uses [Pest](https://pestphp.com), and Fusion Stack adds helpers such as `$this->api()` and `assertApiError()`. Create a test file:

::: code-group
<<< @/tutorial/code/3/OrderTest.php [api/tests/Feature/OrderTest.php]
:::

Each test starts with an empty database, so tests cannot affect each other. Run them, with the style and type checks:

```sh
composer check
```

```text
Tests: … passed (… assertions)
```

`composer check` runs three tools: [Pint](https://laravel.com/docs/pint) checks the code's style, [PHPStan](https://phpstan.org) its types, and Pest the tests. One test checks that every endpoint and field is described in the API reference, so a missing description fails it too.

::: details Pint says a file has style issues
Run `composer format` to fix the style, then `composer check` again.
:::

Next: [filtering, sorting and includes](./4-filtering-sorting-and-includes).
