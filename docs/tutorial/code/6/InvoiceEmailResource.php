<?php

declare(strict_types=1);

namespace App\Http\Resources;

use FusionStack\Laravel\OpenApi\Describe;
use Illuminate\Http\Request;
use Illuminate\Http\Resources\JsonApi\JsonApiResource;

#[Describe('to', 'The email address the invoice was sent to.')]
#[Describe('message', 'A note shown above the invoice, if any.')]
#[Describe('sent_at', 'When the email was sent.')]
#[Describe('order', 'The order whose invoice was sent.')]
final class InvoiceEmailResource extends JsonApiResource
{
    /** @var list<string> */
    public array $attributes = ['to', 'message', 'sent_at'];

    /** @var list<string> */
    public array $relationships = ['order'];

    public function toType(Request $request): string
    {
        return 'invoice-emails';
    }
}
