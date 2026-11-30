<?php

declare(strict_types=1);

namespace Workbench\App\Http\Requests;

use FusionStack\Laravel\Http\ApiRequest;

final class StoreCustomerRequest extends ApiRequest
{
    /**
     * @return array<string, list<string>>
     */
    public function rules(): array
    {
        return [
            'data.type' => ['required', 'in:customers'],
            'data.attributes.full_name' => ['required', 'string', 'max:255'],
            'data.attributes.email' => ['required', 'email', 'unique:customers,email'],
        ];
    }
}
