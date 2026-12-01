<?php

namespace App\Http\Queries;

use App\Models\User;
use FusionStack\Laravel\Query\ApiQuery;

/** @extends ApiQuery<User> */
final class UserQuery extends ApiQuery
{
    protected string $model = User::class;

    protected array $sorts = ['name', 'created_at'];

    protected string $defaultSort = 'name';
}
