<?php

declare(strict_types=1);

namespace App\Http\Resources;

use FusionStack\Laravel\OpenApi\Describe;
use Illuminate\Http\Resources\JsonApi\JsonApiResource;

#[Describe('status', 'Where the order is in fulfilment.', values: [
    'pending' => 'Placed, awaiting payment',
    'paid' => 'Paid, not yet shipped',
    'shipped' => 'Handed to the courier',
    'cancelled' => 'Cancelled before shipping',
])]
#[Describe('total_cents', 'The order total in the smallest unit of the currency, such as pence.')]
#[Describe('currency', 'An ISO 4217 currency code: EUR, GBP or USD.')]
#[Describe('created_at', 'When the order was placed.')]
#[Describe('team', 'The team that placed the order.')]
final class OrderResource extends JsonApiResource
{
    /** @var list<string> */
    public array $attributes = ['status', 'total_cents', 'currency', 'created_at'];

    /** @var list<string> */
    public array $relationships = ['team'];
}
