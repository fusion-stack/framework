<?php

declare(strict_types=1);

namespace Workbench\App\Http\Requests;

use FusionStack\Laravel\Http\ApiRequest;

final class StoreOrderRequest extends ApiRequest
{
    /**
     * Descriptions for the API reference; names are the latest version's.
     *
     * @return array<string, array<string, mixed>|string>
     */
    public function describe(): array
    {
        return [
            'total_cents' => ['description' => 'The order total in the smallest unit of the currency.', 'example' => 4999],
            'currency' => ['description' => 'An ISO 4217 currency code.', 'example' => 'GBP'],
            'customer' => 'The customer placing the order.',
        ];
    }

    /**
     * @return array<string, list<string>>
     */
    public function rules(): array
    {
        return [
            'data.type' => ['required', 'in:orders'],
            'data.attributes.total_cents' => ['required', 'integer', 'min:0'],
            'data.attributes.currency' => ['required', 'string', 'size:3'],
            'data.relationships.customer.data.id' => ['required', 'exists:customers,id'],
        ];
    }
}
