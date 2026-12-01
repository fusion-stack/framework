<?php

declare(strict_types=1);

namespace App\Http\Queries;

use App\Models\InvoiceEmail;
use FusionStack\Laravel\Auth\ApiClient;
use FusionStack\Laravel\Query\ApiQuery;
use Illuminate\Database\Eloquent\Builder;

/** @extends ApiQuery<InvoiceEmail> */
final class InvoiceEmailQuery extends ApiQuery
{
    protected string $model = InvoiceEmail::class;

    protected ?string $type = 'invoice-emails';

    protected array $fields = [
        'invoice-emails' => ['to', 'message', 'sent_at', 'order'],
    ];

    protected string $defaultSort = '-created_at';

    /** Only the emails of the order in the URL: /v1/orders/{order}/invoice-emails. */
    protected function scope(Builder $query, ?ApiClient $client): void
    {
        $query->where('order_id', $this->request->route('order'));
    }
}
