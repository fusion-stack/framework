<?php

declare(strict_types=1);

namespace Workbench\App\Http\Resources;

use FusionStack\Laravel\OpenApi\Describe;
use Illuminate\Http\Resources\JsonApi\JsonApiResource;

#[Describe('full_name', "The customer's name as they gave it.")]
#[Describe('orders', 'Orders the customer has placed, newest first.')]
final class CustomerResource extends JsonApiResource
{
    /** @var list<string> */
    public array $attributes = ['full_name', 'email', 'created_at'];

    /** @var list<string> */
    public array $relationships = ['orders'];
}
