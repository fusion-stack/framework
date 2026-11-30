<?php

declare(strict_types=1);

namespace Workbench\App\Http\Queries;

use FusionStack\Laravel\Query\ApiQuery;
use Workbench\App\Models\Customer;

/**
 * Offset pagination with a total, to show the other pagination style.
 *
 * @extends ApiQuery<Customer>
 */
final class CustomerQuery extends ApiQuery
{
    protected string $model = Customer::class;

    protected array $includes = ['orders'];

    protected array $fields = [
        'customers' => ['full_name', 'email', 'created_at', 'orders'],
        'orders' => ['reference', 'status', 'total_cents', 'currency', 'created_at', 'customer'],
    ];

    protected array $filters = ['email' => ['eq']];

    protected array $sorts = ['full_name', 'created_at'];

    protected string $pagination = 'offset';

    protected bool $withTotal = true;
}
