<?php

declare(strict_types=1);

namespace Workbench\App\Http\Requests;

use FusionStack\Laravel\Http\ApiRequest;

final class StoreOrderRequest extends ApiRequest
{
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
