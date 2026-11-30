<?php

declare(strict_types=1);

namespace Workbench\App\Http\Resources;

use Illuminate\Http\Resources\JsonApi\JsonApiResource;

final class CustomerResource extends JsonApiResource
{
    /** @var list<string> */
    public array $attributes = ['full_name', 'email', 'created_at'];

    /** @var list<string> */
    public array $relationships = ['orders'];
}
