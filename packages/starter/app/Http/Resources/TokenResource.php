<?php

declare(strict_types=1);

namespace App\Http\Resources;

use FusionStack\Laravel\OpenApi\Describe;
use Illuminate\Http\Resources\JsonApi\JsonApiResource;

/**
 * A new Sanctum token. `plain_text_token` is only in the response that creates it.
 */
#[Describe('name', 'What the token is for.')]
#[Describe('abilities', 'The scopes the token grants. * grants every scope.', example: ['teams:read'])]
#[Describe('plain_text_token', 'Send it as Authorization: Bearer <token>. It is shown once and cannot be retrieved later.', example: '1|kQ7f2mX9…')]
#[Describe('created_at', 'When the token was created.')]
final class TokenResource extends JsonApiResource
{
    /** @var list<string> */
    public array $attributes = ['name', 'abilities', 'plain_text_token', 'created_at'];
}
