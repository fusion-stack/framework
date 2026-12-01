<?php

declare(strict_types=1);

use App\Mail\InvoiceMail;
use App\Models\InvoiceEmail;
use App\Models\Order;
use Illuminate\Support\Facades\Mail;

function invoiceEmail(Order $order, string $to = 'accounts@acme.test'): array
{
    return ['data' => [
        'type' => 'invoice-emails',
        'attributes' => ['to' => $to],
        'relationships' => ['order' => ['data' => ['type' => 'orders', 'id' => (string) $order->id]]],
    ]];
}

it('emails the invoice of a paid order, once per idempotency key', function (): void {
    Mail::fake();
    $order = Order::factory()->create(['status' => 'paid']);
    $api = $this->api()->withKey(apiKey('invoices:send'))->withIdempotencyKey('invoice-1');

    $api->postJson('/v1/invoice-emails', invoiceEmail($order))
        ->assertCreated()
        ->assertJsonApiResource('invoice-emails')
        ->assertJsonPath('data.attributes.to', 'accounts@acme.test');
    $api->postJson('/v1/invoice-emails', invoiceEmail($order))->assertCreated()->assertIdempotentReplay();

    Mail::assertSentCount(1);
    Mail::assertSent(InvoiceMail::class, fn (InvoiceMail $mail): bool => $mail->hasTo('accounts@acme.test') && $mail->order->is($order));
    expect(InvoiceEmail::query()->sole()->sent_at)->not->toBeNull();
});

it('refuses to email the invoice of an unpaid order', function (): void {
    Mail::fake();
    $order = Order::factory()->create(['status' => 'pending']);

    $this->api()->withKey(apiKey('invoices:send'))->postJson('/v1/invoice-emails', invoiceEmail($order))
        ->assertApiError('order_not_paid', 409)
        ->assertJsonPath('errors.0.source.pointer', '/data/relationships/order/data/id');

    Mail::assertNothingSent();
    expect(InvoiceEmail::query()->count())->toBe(0);
});

it("lists only that order's invoice emails", function (): void {
    Mail::fake();
    [$order, $other] = Order::factory(2)->create(['status' => 'shipped']);
    $api = $this->api()->withKey(apiKey('invoices:send', 'orders:read'));
    $api->postJson('/v1/invoice-emails', invoiceEmail($order, 'a@acme.test'))->assertCreated();
    $api->postJson('/v1/invoice-emails', invoiceEmail($other, 'b@acme.test'))->assertCreated();

    $api->getJson("/v1/orders/{$order->id}/invoice-emails")
        ->assertJsonApiCollection('invoice-emails', 1)
        ->assertJsonPath('data.0.attributes.to', 'a@acme.test');
    $api->getJson('/v1/orders/999/invoice-emails')->assertApiError('not_found', 404);
});

it('needs the invoices:send scope to email an invoice', function (): void {
    Mail::fake();

    $this->api()->withKey(apiKey('orders:read', 'orders:write'))
        ->postJson('/v1/invoice-emails', invoiceEmail(Order::factory()->create(['status' => 'paid'])))
        ->assertApiError('insufficient_scope', 403);

    Mail::assertNothingSent();
});
