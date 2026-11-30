<?php

declare(strict_types=1);

namespace App\Http\Resources;

use FusionStack\Laravel\OpenApi\Describe;
use Illuminate\Http\Resources\JsonApi\JsonApiResource;

#[Describe('name', "The team's display name.")]
#[Describe('plan', "The team's subscription plan.", values: [
    'free' => 'Up to 3 members',
    'pro' => 'Up to 50 members',
    'enterprise' => 'Unlimited members, with SSO',
])]
#[Describe('created_at', 'When the team was created.')]
#[Describe('updated_at', 'When the team was last changed.')]
final class TeamResource extends JsonApiResource
{
    /** @var list<string> */
    public array $attributes = ['name', 'plan', 'created_at', 'updated_at'];
}
