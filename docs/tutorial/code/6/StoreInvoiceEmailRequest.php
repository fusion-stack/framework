<?php

declare(strict_types=1);

namespace App\Http\Requests;

use FusionStack\Laravel\Http\ApiRequest;

final class StoreInvoiceEmailRequest extends ApiRequest
{
    /** @return array<string, array<string, mixed>|string> */
    public function describe(): array
    {
        return [
            'to' => ['description' => 'The email address to send the invoice to.', 'example' => 'accounts@acme.test'],
            'message' => ['description' => 'A note to show above the invoice.', 'example' => 'Thanks for your order!'],
            'order' => 'The order whose invoice to send. It must be paid or shipped.',
        ];
    }

    /** @return array<string, list<mixed>> */
    public function rules(): array
    {
        return [
            'data.type' => ['required', 'in:invoice-emails'],
            'data.attributes.to' => ['required', 'email', 'max:255'],
            'data.attributes.message' => ['sometimes', 'nullable', 'string', 'max:2000'],
            'data.relationships.order.data.id' => ['required', 'exists:orders,id'],
        ];
    }
}
