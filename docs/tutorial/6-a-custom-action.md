# 6. A custom action: emailing an invoice

So far every endpoint creates or reads orders. Real APIs also *do* things: send an invoice, refund a payment, ship an order. In this step you add an endpoint that emails an order's invoice, and meet the pattern Fusion Stack recommends for actions like it.

## An action as a resource

It is tempting to add `POST /v1/orders/{order}/send-invoice`. Instead, model the action as creating a resource: an **invoice email**. Sending an invoice becomes `POST /v1/invoice-emails`, with the order as a relationship.

This costs one small table, and gives you a lot for free:

- **History.** Every invoice sent is a record you can list: who it went to, and when. "Did the customer get their invoice?" has an answer.
- **The same rules as everything else.** Validation, scopes, errors, idempotency and the API reference work exactly as for orders.
- **Safe retries.** Sending an email twice is a real mistake. You will see below how one header prevents it.

## The table and the model

```sh
php artisan make:model InvoiceEmail -m
```

```text
INFO Model [app/Models/InvoiceEmail.php] created successfully.
INFO Migration [database/migrations/…_create_invoice_emails_table.php] created successfully.
```

::: code-group
<<< @/tutorial/code/6/create_invoice_emails_table.php [api/database/migrations/…_create_invoice_emails_table.php]
:::

::: code-group
<<< @/tutorial/code/6/InvoiceEmail.php [api/app/Models/InvoiceEmail.php]
:::

```sh
php artisan migrate
```

```text
INFO Running migrations.
…_create_invoice_emails_table … DONE
```

## The email

A Laravel **mailable** is one email: its subject and its content. Create the file:

::: code-group
<<< @/tutorial/code/6/InvoiceMail.php [api/app/Mail/InvoiceMail.php]
:::

The project sends email to its log file, `storage/logs/laravel.log`, so you can see each one without an email account. In production you set `MAIL_MAILER` in `.env` to a real service, such as SMTP or Postmark.

## An error of your own

Only paid or shipped orders have an invoice to send. When a client tries to send one for a pending order, it should get an error it can recognise, like the package's own. Add a code to the API's error codes, in `app/Api/ErrorCode.php`:

::: code-group
<<< @/tutorial/code/6/ErrorCode.php{19-20,27,35} [api/app/Api/ErrorCode.php]
:::

`409 Conflict` means the request is valid, but the state of the order does not allow it. `#[Description]` explains the code in the API reference, so client developers know to handle it.

## The resource, query and form request

These follow the same pattern as orders in step 3. The resource names its type `invoice-emails`, and the query only lists the emails of the order in the URL, with `scope()`:

::: code-group
<<< @/tutorial/code/6/InvoiceEmailResource.php [api/app/Http/Resources/InvoiceEmailResource.php]
<<< @/tutorial/code/6/InvoiceEmailQuery.php [api/app/Http/Queries/InvoiceEmailQuery.php]
<<< @/tutorial/code/6/StoreInvoiceEmailRequest.php [api/app/Http/Requests/StoreInvoiceEmailRequest.php]
:::

`scope()` runs before any filter or sort the client sends, so no query parameter can reach another order's emails. It is also where you would limit each caller to their own team's records.

## The endpoints

::: code-group
<<< @/tutorial/code/6/InvoiceEmailController.php [api/app/Http/Controllers/InvoiceEmailController.php]
:::

Sending an invoice needs its own scope, `invoices:send`. A program that places orders does not need to send invoices too, and the reporting key from step 5 can still list them, with `orders:read`.

Add the two routes inside the `v1` group:

::: code-group
<<< @/tutorial/code/6/api.php{5,38-39} [api/routes/api.php]
:::

## Try it

Order 2, from step 4's seeder, is paid. Send its invoice:

```sh
curl localhost:8000/v1/invoice-emails -H "Authorization: Bearer $KEY" -H "Content-Type: application/vnd.api+json" \
  -H "Idempotency-Key: invoice-order-2" \
  -d '{"data":{"type":"invoice-emails","attributes":{"to":"accounts@acme.test","message":"Thanks for your order!"},"relationships":{"order":{"data":{"type":"orders","id":"2"}}}}}'
```

```json
{
  "data": {
    "id": "1",
    "type": "invoice-emails",
    "attributes": { "to": "accounts@acme.test", "message": "Thanks for your order!", "sent_at": "2026-12-01T10:41:07.000000Z" }
  }
}
```

The email is in the log. Its subject:

```sh
grep "Subject:" storage/logs/laravel.log | tail -n 1
```

```text
Subject: Invoice for order 2
```

### Retry safely

Suppose the connection dropped before your program saw the response. Did the email go? It cannot tell, so it sends the request again, with the same **idempotency key**:

```sh
curl localhost:8000/v1/invoice-emails -H "Authorization: Bearer $KEY" -H "Content-Type: application/vnd.api+json" \
  -H "Idempotency-Key: invoice-order-2" \
  -d '{"data":{"type":"invoice-emails","attributes":{"to":"accounts@acme.test","message":"Thanks for your order!"},"relationships":{"order":{"data":{"type":"orders","id":"2"}}}}}'
```

```json
{
  "data": {
    "id": "1",
    "type": "invoice-emails",
    "attributes": { "to": "accounts@acme.test", "message": "Thanks for your order!", "sent_at": "2026-12-01T10:41:07.000000Z" }
  }
}
```

The same response, with the same `id`. Fusion Stack saw the key again and replayed the first response, without running the controller: no second email was sent. An operation that is safe to repeat like this is **idempotent**. Your program chooses the key, one per invoice it means to send, such as a random ID it keeps until the request succeeds. The [idempotency](../concepts/idempotency) page has the details.

The order's history shows one email:

```sh
curl -g "localhost:8000/v1/orders/2/invoice-emails?fields[invoice-emails]=to,sent_at" -H "Authorization: Bearer $KEY"
```

```json
{
  "data": [{ "id": "1", "type": "invoice-emails", "attributes": { "to": "accounts@acme.test", "sent_at": "2026-12-01T10:41:07.000000Z" } }],
  "links": { "first": "http://localhost:8000/v1/orders/2/invoice-emails?…", "prev": null, "next": null },
  "meta": { "page": { "size": 25 } }
}
```

### Break a rule

Order 1, from step 3, is still pending:

```sh
curl localhost:8000/v1/invoice-emails -H "Authorization: Bearer $KEY" -H "Content-Type: application/vnd.api+json" \
  -d '{"data":{"type":"invoice-emails","attributes":{"to":"accounts@acme.test"},"relationships":{"order":{"data":{"type":"orders","id":"1"}}}}}'
```

```json
{
  "errors": [
    {
      "status": "409",
      "code": "order_not_paid",
      "title": "Order not paid",
      "detail": "Order 1 is pending: only paid and shipped orders have an invoice.",
      "source": { "pointer": "/data/relationships/order/data/id" },
      "meta": { "request_id": "req_01m8rhb4n6m2k8j4h2g6f8d0s2" }
    }
  ]
}
```

Your own error looks just like the package's. A web app can check `code` and show "Send the invoice once the order is paid" rather than a generic failure.

::: details The retry sent a second email
The two requests must have the same `Idempotency-Key`, and the same body: a different body with the same key is refused with a `422 idempotency_key_mismatch`, as it is probably a mistake. Without the header, each request is new.
:::

::: details Nothing is in storage/logs/laravel.log
Check `MAIL_MAILER=log` in `.env`. If you changed it to a real service, the email went there instead.
:::

## Test it

`Mail::fake()` stops tests sending real email, and lets them check what would have been sent:

::: code-group
<<< @/tutorial/code/6/InvoiceEmailTest.php [api/tests/Feature/InvoiceEmailTest.php]
:::

```sh
composer check
```

```text
Tests: … passed (… assertions)
```

Next: generating the SDK and building a Nuxt page, which is being written.
