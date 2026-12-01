# 8. Your first breaking change, with versioning

The shop wants to take payment in yen, which has no cents, so the name `total_cents` is wrong. Renaming it to `total` is a **breaking change**: every client that reads `total_cents`, such as the web app or a partner's reporting tool, would break the moment you deploy.

Fusion Stack's answer is **versioning**. Each client is pinned to a **version** of the API, a date such as `2026-12-01`. Your code only ever implements the newest version. For older ones, you write a small **version change** that translates between the two shapes, and Fusion Stack applies it to their requests and responses. Old clients keep working, unchanged, until they choose to upgrade. The [versioning](../concepts/versioning) page explains the design.

Run the commands in the `api` folder:

```sh
cd api
```

## Turn versioning on

Versioning is off in a new project, so you can build without thinking about it. Turn it on before the first breaking change, in `config/api.php`, with today's API as the first version:

::: code-group

```diff [api/config/api.php]
         // example below. See app/Api/Versions/RenameTierToPlan.php.
-        'enabled' => false,
+        'enabled' => true,

-        'latest' => null,
+        'latest' => '2026-12-01',
```

:::

Any date works, as long as later versions have later dates. Every response now says which version it speaks:

```sh
curl -s -D - -o /dev/null localhost:8000/v1/orders/2 -H "Authorization: Bearer $KEY" | grep "^Api-Version"
```

```text
Api-Version: 2026-12-01
```

The web app pins itself to the version its client was generated for, and sends it as `Api-Version`. Its client was generated before versioning was on, so the API now refuses it with a `400 invalid_api_version`. Generate it again, so it pins `2026-12-01`:

```sh
cd ..
npm run api
```

```text
Wrote packages/client/index.ts
```

The web app reads the version when it starts, so restart it: in the first terminal, press <kbd>Ctrl</kbd>+<kbd>C</kbd>, then run it again.

<!-- test: background http://localhost:3000 http://localhost:8000 -->
```sh
npm run dev
```

Back in the second terminal, return to the API:

```sh
cd api
```

## Make the change

Create the version change, for a new version, `2027-01-15`:

```sh
php artisan api:version:make RenameTotalCentsToTotal --date=2027-01-15
```

```text
INFO Created app/Api/Versions/RenameTotalCentsToTotal.php.
INFO Registered for 2027-01-15, an unreleased version. Release it with: php artisan api:version:release 2027-01-15.
```

Fill it in:

::: code-group
<<< @/tutorial/code/8/RenameTotalCentsToTotal.php{14,17,22,28} [api/app/Api/Versions/RenameTotalCentsToTotal.php]
:::

It works in both directions. A request from an older client is translated **up**, so `total_cents` arrives in your code as `total`. A response is translated **down**, so the older client gets `total_cents` back. `renameAttribute` is one of several helpers, for renames, removals, moved and nested attributes, and changed values.

Now change your code to the new shape. Rename the column:

```sh
php artisan make:migration rename_total_cents_to_total_on_orders_table
```

::: code-group
<<< @/tutorial/code/8/rename_total_cents_to_total_on_orders_table.php [api/database/migrations/…_rename_total_cents_to_total_on_orders_table.php]
:::

```sh
php artisan migrate
```

Then rename `total_cents` to `total` everywhere in the app's code: the model, resource, query, form request, controller, mailable, factory and seeder. Use your editor's find and replace on those folders, or this command:

```sh
perl -pi -e 's/total_cents/total/g' $(grep -rl total_cents app/Models app/Http app/Mail database/factories database/seeders)
```

Leave the version change, the migrations and the tests alone: they mean `total_cents` on purpose.

## Release the version

```sh
php artisan api:version:release 2027-01-15
```

```text
INFO Set the default version to 2026-12-01, so clients without an Api-Version header keep their current behaviour.
INFO Released 2027-01-15 as the latest version.
```

`2027-01-15` is now the **latest** version. Clients that send no `Api-Version` header and have no pinned key get the **default**, which stays `2026-12-01`: a client that never heard of versions must not break either.

## Try it

A client on the old version, such as your `curl` without a header, still sees `total_cents`:

```sh
curl -g "localhost:8000/v1/orders/2?fields[orders]=total_cents,currency" -H "Authorization: Bearer $KEY"
```

```json
{ "data": { "id": "2", "type": "orders", "attributes": { "total_cents": 4999, "currency": "GBP" } } }
```

Even `fields[orders]=total_cents` works, though the column is gone: query parameters are translated too, and so are filters and sorts. A client that asks for the new version gets `total`:

```sh
curl -g "localhost:8000/v1/orders/2?fields[orders]=total,currency" -H "Authorization: Bearer $KEY" -H "Api-Version: 2027-01-15"
```

```json
{ "data": { "id": "2", "type": "orders", "attributes": { "total": 4999, "currency": "GBP" } } }
```

The web app was not touched, and is pinned to `2026-12-01`, so it still shows the totals:

```sh
curl -s "localhost:3000/orders?status=paid" -b "fusion_stack_token=$KEY" | grep -o '[£$][0-9.,]*'
```

```text
£49.99
$305.00
```

The API's changelog is written from your version changes' descriptions. The API reference at `http://localhost:8000/docs` shows it too, with a switcher between versions:

```sh
php artisan api:changelog
```

```text
## 2027-01-15
- order.total_cents renamed to order.total, as not every currency has cents.
## 2026-12-01
The first version.
```

::: details A request gets a 400 invalid_api_version
The `Api-Version` header names a version the API does not have. The error's `meta.latest_version` says which is newest. Check the date, or leave the header out to get the default version.
:::

::: details The web app shows invalid_api_version
It is sending the version of a client generated before this one. Run `npm run api` in the `shop` folder, then restart `npm run dev`: the web app reads the version when it starts.
:::

::: details The old version shows total instead of total_cents
The version change is not registered, or not under `2027-01-15`. Check `changes` in `config/api.php`: `php artisan api:version:make` adds it there. `php artisan api:version:list` lists each version with its changes.
:::

## Test it

When versioning is on, a new API key is pinned to the latest version when it is created, as a new integration should start on the newest API. Your key from step 2 and the reporting key from step 5 were created before, so they follow the default. `apiKey()` in the tests creates new keys, so `tests/Feature/OrderTest.php` now tests `2027-01-15`, where orders have `total`. Update it as you did the app's code:

```sh
perl -pi -e 's/total_cents/total/g' tests/Feature/OrderTest.php
```

Your feature tests describe the current API. Older versions get tests of their own: one that asks for each version and checks its shape, and one for the version change itself:

::: code-group
<<< @/tutorial/code/8/OrderVersionsTest.php [api/tests/Feature/OrderVersionsTest.php]
<<< @/tutorial/code/8/RenameTotalCentsToTotalTest.php [api/tests/Unit/RenameTotalCentsToTotalTest.php]
:::

```sh
composer check
```

```text
Tests: … passed (… assertions)
```

## Upgrade the web app

The web app works, but it is on the old version. Upgrade it when you are ready: generate the client for the latest version, and let the type checker find what to change.

```sh
cd ..
npm run api
```

<!-- test: skip -->
```sh
npm run typecheck
```

<!-- test: skip -->
```text
app/pages/orders.vue(23,…): error TS2339: Property 'total_cents' does not exist on type 'Order'.
```

The client describes `2027-01-15` now, where orders have `total`. Change the line it names:

::: code-group

```diff [web/app/pages/orders.vue]
-const money = (order: Order) => new Intl.NumberFormat('en-GB', { style: 'currency', currency: order.currency }).format(order.total_cents / 100);
+const money = (order: Order) => new Intl.NumberFormat('en-GB', { style: 'currency', currency: order.currency }).format(order.total / 100);
```

:::

```sh
npm run typecheck
```

Restart the web app, so it sends the new version: in the first terminal, press <kbd>Ctrl</kbd>+<kbd>C</kbd>, then run it again.

<!-- test: background http://localhost:3000 http://localhost:8000 -->
```sh
npm run dev
```

It now sends `Api-Version: 2027-01-15`, and shows the same totals:

```sh
curl -s "localhost:3000/orders?status=paid" -b "fusion_stack_token=$KEY" | grep -o '[£$][0-9.,]*'
```

```text
£49.99
$305.00
```

Each client upgrades in its own time, and a breaking change no longer has to break anyone. When no one uses an old version any more, `php artisan api:version:usage` shows you, and you can retire it.

Next: deploy, which is being written.
