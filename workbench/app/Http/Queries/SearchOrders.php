<?php

declare(strict_types=1);

namespace Workbench\App\Http\Queries;

use FusionStack\Laravel\Query\Filter;
use Illuminate\Database\Eloquent\Builder;

/** `filter[search]=ada` matches the order reference or the customer's name. */
final class SearchOrders implements Filter
{
    public function operators(): array
    {
        return ['eq'];
    }

    public function apply(Builder $query, string $operator, string $value): void
    {
        $query->where(fn (Builder $query) => $query
            ->where('reference', 'like', "%{$value}%")
            ->orWhereRelation('customer', 'full_name', 'like', "%{$value}%"));
    }
}
