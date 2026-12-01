<?php

declare(strict_types=1);

namespace App\Http\Requests;

use App\Models\Order;
use FusionStack\Laravel\Http\ApiRequest;
use Illuminate\Validation\Rule;

final class StoreOrderRequest extends ApiRequest
{
    /** @return array<string, array<string, mixed>|string> */
    public function describe(): array
    {
        return [
            'total_cents' => ['description' => 'The order total in the smallest unit of the currency.', 'example' => 2500],
            'currency' => ['description' => 'EUR, GBP or USD.', 'example' => 'GBP'],
            'team' => 'The team placing the order.',
        ];
    }

    /** @return array<string, list<mixed>> */
    public function rules(): array
    {
        return [
            'data.type' => ['required', 'in:orders'],
            'data.attributes.total_cents' => ['required', 'integer', 'min:1'],
            'data.attributes.currency' => ['required', Rule::in(Order::CURRENCIES)],
            'data.relationships.team.data.id' => ['required', 'exists:teams,id'],
        ];
    }
}
