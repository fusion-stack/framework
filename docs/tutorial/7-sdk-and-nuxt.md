# 7. Generate the SDK and build a Nuxt page

The API has orders, but the web app from step 2 only shows teams. In this step you generate a typed client for the API, and use it to build an orders page in the Nuxt app: a list with each order's team, a status filter, and a button that emails the invoice.

## Generate the client

The API describes itself in an **OpenAPI** document: every endpoint, what it accepts and what it returns, built from your code. It is what `http://localhost:8000/docs` shows. From it, Fusion Stack generates a TypeScript client, the **SDK**, so the web app knows the API's shape as well as the API does.

Run this in the `shop` folder, not in `api`:

```sh
cd ..
npm run api
```

```text
INFO Everything in the API reference has a description.
INFO Wrote the OpenAPI document for the API to [openapi.json].
Wrote packages/client/index.ts
```

It does three things: checks that every endpoint and field is described, writes `api/openapi.json`, and regenerates `packages/client/index.ts`. Open that file: it has an `Order` type with your descriptions as comments, and a function for each endpoint, such as `ordersIndex` and `invoiceEmailsStore`.

Run `npm run api` whenever you change the API, and commit the three files together. A pull request then shows a change to the API and what it means for the frontend side by side.

## Build the page

Nuxt turns each file in `web/app/pages` into a page. Create the orders page:

::: code-group
<<< @/tutorial/code/7/orders.vue [web/app/pages/orders.vue]
:::

A few things to notice:

- **`useApiData`** fetches on the server, so the first page load arrives with the orders already in it, and fetches again in the browser when `status` changes.
- **The query is typed.** `include('team')` and `filter('status', …)` only accept what `OrderQuery` allows. Ask for `filter('colour', …)` and the build fails, instead of the API refusing it in production.
- **`order.team?.name`.** The client resolves `included` for you: each order's `team` is the team object itself.
- **Errors have codes.** `order_not_paid`, the code you added in step 6, gets its own message.

Add a link to it in the header, in `web/app/app.vue`:

::: code-group

```diff [web/app/app.vue]
   <header>
     <NuxtLink to="/" class="brand">My App</NuxtLink>
+    <NuxtLink to="/orders">Orders</NuxtLink>
     <button v-if="token" data-test="sign-out" @click="signOut">Sign out</button>
```

:::

## Check the types

```sh
npm run typecheck
```

This checks the whole web app against the generated client, and prints nothing more when all is well. Run it, or let your editor do it as you type, after each `npm run api`: when an API change breaks the frontend, this is where you find out.

## Try it

Open `http://localhost:3000/orders` in your browser, signed in as in step 2. Choose **paid** in the status filter: the URL becomes `/orders?status=paid`, and two orders remain. Click **Send invoice** on order 1, which is pending, to see your error message, and on a paid order to send one.

The page is rendered on the server first. You can see its HTML with curl: the web app sends the token in its `fusion_stack_token` cookie to the API, and your API key works there too:

```sh
curl -s "localhost:3000/orders?status=paid" -b "fusion_stack_token=$KEY" | grep -o 'data-test="team">[^<]*'
```

```text
data-test="team">Acme Ltd
data-test="team">Globex
```

::: details npm run api says an endpoint or field has no description
The client and the API reference are only as good as their descriptions, so a missing one stops it. Add the `#[Describe]`, `#[Endpoint]` or `describe()` entry it names, and run it again.
:::

::: details The page shows an error, or is empty
Check that `npm run dev` is still running, and that you are signed in: the sign-in page is at `http://localhost:3000/login`. If you changed the API, run `npm run api` again, so the client matches it.
:::

::: details npm run typecheck reports errors in orders.vue
Usually the client is older than the page: run `npm run api`, then the typecheck again. Otherwise the message names the line, and the type the API expects there.
:::

Next: [your first breaking change](./8-your-first-breaking-change).
