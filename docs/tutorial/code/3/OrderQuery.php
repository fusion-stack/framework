<?php

declare(strict_types=1);

namespace App\Http\Queries;

use App\Models\Order;
use FusionStack\Laravel\Query\ApiQuery;

/** @extends ApiQuery<Order> */
final class OrderQuery extends ApiQuery
{
    protected string $model = Order::class;

    protected array $fields = [
        'orders' => ['status', 'total_cents', 'currency', 'created_at', 'team'],
    ];

    protected string $defaultSort = '-created_at';
}
