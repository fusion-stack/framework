<?php

declare(strict_types=1);

namespace App\Http\Queries;

use App\Models\Order;
use FusionStack\Laravel\OpenApi\Describe;
use FusionStack\Laravel\Query\ApiQuery;

/** @extends ApiQuery<Order> */
#[Describe('status', 'pending, paid, shipped or cancelled.')]
#[Describe('total_cents', 'The total in the smallest unit of the currency, such as 5000 for 50.00.')]
#[Describe('currency', 'EUR, GBP or USD.')]
final class OrderQuery extends ApiQuery
{
    protected string $model = Order::class;

    protected array $includes = ['team'];

    protected array $fields = [
        'orders' => ['status', 'total_cents', 'currency', 'created_at', 'team'],
        'teams' => ['name', 'plan', 'created_at', 'updated_at'],
    ];

    protected array $filters = [
        'status' => ['eq', 'in'],
        'total_cents' => ['gte', 'lte'],
        'currency' => ['eq'],
    ];

    protected array $sorts = ['created_at', 'total_cents'];

    protected string $defaultSort = '-created_at';
}
