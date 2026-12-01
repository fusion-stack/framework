# 4. Filtering, sorting and includes

A shop's staff want the paid orders, the biggest orders first, or the orders with the name of the team that placed each one. In this step you let clients ask for those, with the query string, and see what happens when they ask for something you did not allow.

## Some orders to work with

Made-up data makes results hard to check, so add a **seeder** that creates two teams with orders you know. A seeder fills the database with data, for development:

::: code-group
<<< @/tutorial/code/4/OrderSeeder.php [api/database/seeders/OrderSeeder.php]
:::

Run it:

```sh
php artisan db:seed --class=OrderSeeder
```

```text
INFO Seeding database.
```

Also add it to the main seeder, so the orders come back whenever you rebuild the database with `php artisan migrate:fresh --seed`:

::: code-group

```diff [api/database/seeders/DatabaseSeeder.php]
         Team::factory(12)->create();
+
+        $this->call(OrderSeeder::class);
     }
```

:::

## Allow filters, sorts and includes

Every collection endpoint in Fusion Stack starts closed: a client can only filter, sort or include what its query class allows. Update the query:

::: code-group
<<< @/tutorial/code/4/OrderQuery.php{10-12,17,21,24-30} [api/app/Http/Queries/OrderQuery.php]
:::

| Property | What it allows |
| --- | --- |
| `$includes` | Related resources a client may ask for with `?include=`, in the same response. |
| `$fields` | The fields of each type a client may pick with `?fields[type]=`. |
| `$filters` | Each attribute a client may filter by, with the operators it may use: `eq` (the default), `in`, `gte` (at least), `lte` (at most) and others. |
| `$sorts` | The attributes a client may sort by with `?sort=`. A `-` in front sorts in descending order. |

`#[Describe]` explains each filter in the API reference. The [glossary](../glossary) explains the terms.

## Filter

The paid orders, with only the attributes you need:

```sh
curl -g "localhost:8000/v1/orders?filter[status]=paid&fields[orders]=status,total_cents,currency"
```

```json
{
  "data": [
    { "id": "2", "type": "orders", "attributes": { "status": "paid", "total_cents": 4999, "currency": "GBP" } },
    { "id": "6", "type": "orders", "attributes": { "status": "paid", "total_cents": 30500, "currency": "USD" } }
  ],
  "links": { "first": "http://localhost:8000/v1/orders?…", "prev": null, "next": null },
  "meta": { "page": { "size": 25 } }
}
```

`fields[orders]` is a **sparse fieldset**: the response has only the attributes you asked for, which keeps it small. Without it, you get them all.

## Combine filters, and sort

Paid or shipped orders of at least 50.00, the biggest first:

```sh
curl -g "localhost:8000/v1/orders?filter[status][in]=paid,shipped&filter[total_cents][gte]=5000&sort=-total_cents&fields[orders]=status,total_cents"
```

```json
{
  "data": [
    { "id": "6", "type": "orders", "attributes": { "status": "paid", "total_cents": 30500 } },
    { "id": "3", "type": "orders", "attributes": { "status": "shipped", "total_cents": 12000 } },
    { "id": "7", "type": "orders", "attributes": { "status": "shipped", "total_cents": 7250 } }
  ],
  "links": { "first": "http://localhost:8000/v1/orders?…", "prev": null, "next": null },
  "meta": { "page": { "size": 25 } }
}
```

Filters on different attributes all apply. Order 2, for 49.99, is paid but too small.

## Include related resources

The orders in dollars, with the name of each order's team:

```sh
curl -g "localhost:8000/v1/orders?filter[currency]=USD&include=team&fields[orders]=total_cents,team&fields[teams]=name"
```

```json
{
  "data": [
    {
      "id": "5",
      "type": "orders",
      "attributes": { "total_cents": 800 },
      "relationships": { "team": { "data": { "id": "14", "type": "teams" } } }
    },
    {
      "id": "6",
      "type": "orders",
      "attributes": { "total_cents": 30500 },
      "relationships": { "team": { "data": { "id": "14", "type": "teams" } } }
    },
    {
      "id": "7",
      "type": "orders",
      "attributes": { "total_cents": 7250 },
      "relationships": { "team": { "data": { "id": "14", "type": "teams" } } }
    }
  ],
  "links": { "first": "http://localhost:8000/v1/orders?…", "prev": null, "next": null },
  "meta": { "page": { "size": 25 } },
  "included": [{ "id": "14", "type": "teams", "attributes": { "name": "Globex" } }]
}
```

Each order points to its team in `relationships`, and the team itself is in `included`, once, however many orders share it. A client gets everything it needs to show the list in one request, rather than one more request per order. The database is asked once for the orders and once for their teams, however many there are.

## Ask for something not allowed

Sort by status, which the query does not allow:

```sh
curl -g "localhost:8000/v1/orders?sort=status"
```

```json
{
  "errors": [
    {
      "status": "400",
      "code": "invalid_sort",
      "title": "Invalid sort",
      "detail": "Results cannot be sorted by [status]. Available: created_at, total_cents.",
      "source": { "parameter": "sort" },
      "meta": { "request_id": "req_01m8rf3bq5a2kz7v9x4c6d8e1f" }
    }
  ]
}
```

The API refuses, rather than ignoring the parameter and returning results in another order: the client would show them as sorted without anyone noticing. The error lists what is available. Unknown filters, operators and includes are refused the same way. Every query a client can run is one you planned for, and can index the database for.

::: details The filter is ignored, or a 400 says the filter is unknown
Check the brackets: `filter[status][in]=paid,shipped`, with the attribute first and then the operator. Without `-g`, curl reads the brackets itself, as in step 2.
:::

::: details The IDs or teams in the output differ from yours
The seeder ran more than once, which adds the teams and orders again. To start again, run `php artisan migrate:fresh --seed`: it empties the database and runs every seeder. Then create an API key again, as in step 2, as the old one is gone.
:::

## Test it

Add tests for a combined filter and sort, an include and a refused request, to `tests/Feature/OrderTest.php`:

::: code-group
<<< @/tutorial/code/4/OrderTest.php{43-66} [api/tests/Feature/OrderTest.php]
:::

```sh
composer check
```

```text
Tests: … passed (… assertions)
```

Next: [authentication and scopes](./5-authentication-and-scopes).
