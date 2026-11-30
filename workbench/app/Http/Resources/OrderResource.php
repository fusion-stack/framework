<?php

declare(strict_types=1);

namespace Workbench\App\Http\Resources;

use Illuminate\Http\Resources\JsonApi\JsonApiResource;

final class OrderResource extends JsonApiResource
{
    /** @var list<string> */
    public array $attributes = ['reference', 'status', 'total_cents', 'currency', 'created_at'];

    /** @var list<string> */
    public array $relationships = ['customer'];
}
