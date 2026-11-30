<?php

declare(strict_types=1);

namespace App\Http\Controllers;

use App\Api\ErrorCode;
use App\Http\Requests\CreateTokenRequest;
use App\Http\Resources\TokenResource;
use App\Models\User;
use FusionStack\Laravel\Errors\ApiException;
use FusionStack\Laravel\OpenApi\Endpoint;
use Illuminate\Support\Facades\Hash;

/**
 * Sanctum tokens for first-party apps, such as a mobile app, that sign in with a user's email
 * and password. Servers and other integrations use API keys instead: php artisan api:key:create.
 */
final class TokenController
{
    #[Endpoint('Create a token', "Signs in with a user's email and password, and returns a token for their requests.")]
    public function store(CreateTokenRequest $request): TokenResource
    {
        $user = User::query()->where('email', $request->string('data.attributes.email')->toString())->first();

        if ($user === null || ! Hash::check($request->string('data.attributes.password')->toString(), $user->password)) {
            throw new ApiException(ErrorCode::InvalidCredentials, 'The email address or password is wrong.');
        }

        /** @var list<string> $scopes */
        $scopes = $request->validated('data.attributes.scopes', ['*']);
        $token = $user->createToken($request->string('data.attributes.name')->toString(), $scopes);
        // Not saved: the token is stored only as a hash.
        $token->accessToken->setAttribute('plain_text_token', $token->plainTextToken);

        return new TokenResource($token->accessToken);
    }
}
