<?php

declare(strict_types=1);

namespace Workbench\App\Http\Queries;

use FusionStack\Laravel\Query\ApiQuery;
use Workbench\App\Models\Order;

/** @extends ApiQuery<Order> */
final class OrderQuery extends ApiQuery
{
    protected string $model = Order::class;

    protected array $includes = ['customer'];

    protected array $fields = [
        'orders' => ['reference', 'status', 'total_cents', 'currency', 'created_at', 'customer'],
        'customers' => ['full_name', 'email', 'created_at', 'orders'],
    ];

    protected array $filters = [
        'status' => ['eq', 'in'],
        'total_cents' => ['gte', 'lte', 'gt', 'lt'],
        'currency' => ['eq'],
        'search' => SearchOrders::class,
    ];

    protected array $sorts = ['created_at', 'total_cents', 'reference'];

    protected string $defaultSort = '-created_at';
}
