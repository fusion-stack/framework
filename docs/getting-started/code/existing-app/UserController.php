<?php

namespace App\Http\Controllers\Api;

use App\Http\Queries\UserQuery;
use App\Http\Resources\UserResource;
use FusionStack\Laravel\Auth\RequiresScope;
use FusionStack\Laravel\OpenApi\Endpoint;
use Illuminate\Http\Resources\Json\AnonymousResourceCollection;

final class UserController
{
    #[RequiresScope('users:read')]
    #[Endpoint('List users', 'Everyone with an account, by name.')]
    public function index(UserQuery $query): AnonymousResourceCollection
    {
        return UserResource::collection($query->paginate());
    }
}
