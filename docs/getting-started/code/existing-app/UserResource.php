<?php

namespace App\Http\Resources;

use FusionStack\Laravel\OpenApi\Describe;
use Illuminate\Http\Resources\JsonApi\JsonApiResource;

#[Describe('name', 'The name the user signed up with.')]
#[Describe('created_at', 'When the user signed up.')]
final class UserResource extends JsonApiResource
{
    /** @var list<string> */
    public array $attributes = ['name', 'created_at'];
}
