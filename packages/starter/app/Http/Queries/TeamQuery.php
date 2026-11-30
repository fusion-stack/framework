<?php

declare(strict_types=1);

namespace App\Http\Queries;

use App\Models\Team;
use FusionStack\Laravel\OpenApi\Describe;
use FusionStack\Laravel\Query\ApiQuery;

/**
 * What clients may ask of the teams endpoints: `?filter[plan][in]=pro,enterprise&sort=name`.
 * Anything not listed here is rejected with a 400, never silently ignored.
 *
 * @extends ApiQuery<Team>
 */
#[Describe('plan', 'free, pro or enterprise.')]
#[Describe('created_at', 'An ISO 8601 date or time, such as 2027-01-15.')]
final class TeamQuery extends ApiQuery
{
    protected string $model = Team::class;

    protected array $fields = [
        'teams' => ['name', 'plan', 'created_at', 'updated_at'],
    ];

    protected array $filters = [
        'plan' => ['eq', 'in'],
        'created_at' => ['gte', 'lte'],
    ];

    protected array $sorts = ['name', 'created_at'];

    protected string $defaultSort = '-created_at';

    // To show each caller only their own teams, restrict the query in scope():
    //
    // protected function scope(Builder $query, ?ApiClient $client): void
    // {
    //     $query->where('owner_id', $this->request->user()?->getAuthIdentifier());
    // }
}
