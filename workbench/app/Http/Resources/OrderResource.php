<?php

declare(strict_types=1);

namespace Workbench\App\Http\Resources;

use FusionStack\Laravel\OpenApi\Describe;
use Illuminate\Http\Resources\JsonApi\JsonApiResource;

#[Describe('reference', 'Shown to the customer on receipts and emails.')]
#[Describe('status', 'Where the order is in fulfilment.', values: [
    'pending' => 'Placed, awaiting payment',
    'paid' => 'Paid, not yet shipped',
    'shipped' => 'Handed to the courier',
    'cancelled' => 'Cancelled before shipping',
])]
#[Describe('total_cents', 'The order total in the smallest unit of the currency.')]
#[Describe('currency', 'An ISO 4217 currency code.')]
#[Describe('customer', 'The customer who placed the order.')]
final class OrderResource extends JsonApiResource
{
    /** @var list<string> */
    public array $attributes = ['reference', 'status', 'total_cents', 'currency', 'created_at'];

    /** @var list<string> */
    public array $relationships = ['customer'];
}
