<?php

declare(strict_types=1);

use App\Models\Team;
use App\Models\User;
use FusionStack\Laravel\Testing\ApiTestResponse;

/**
 * @param  array<string, mixed>  $attributes
 */
function createToken(array $attributes = []): ApiTestResponse
{
    return test()->api()->postJson('/v1/tokens', ['data' => ['type' => 'tokens', 'attributes' => [
        'email' => 'ada@example.com', 'password' => 'password', 'name' => 'Test', ...$attributes,
    ]]]);
}

beforeEach(function (): void {
    User::factory()->create(['email' => 'ada@example.com']);
});

it('signs in and uses the token', function (): void {
    Team::factory()->create(['name' => 'Acme']);

    $token = createToken()->assertCreated()
        ->assertJsonPath('data.attributes.abilities', ['*'])
        ->json('data.attributes.plain_text_token');

    $this->api()->withToken($token)->getJson('/v1/teams')->assertJsonPath('data.0.attributes.name', 'Acme');
});

it('grants only the scopes asked for', function (): void {
    $token = createToken(['scopes' => ['teams:read']])->assertCreated()->json('data.attributes.plain_text_token');

    $this->api()->withToken($token)->getJson('/v1/teams')->assertOk();
    $this->api()->withToken($token)
        ->postJson('/v1/teams', ['data' => ['type' => 'teams', 'attributes' => ['name' => 'Acme']]])
        ->assertApiError('insufficient_scope', 403);
});

it('rejects a wrong password or an unknown email', function (array $attributes): void {
    createToken($attributes)->assertApiError('invalid_credentials', 401)->assertJsonMissingPath('data');
})->with([
    'wrong password' => [['password' => 'wrong']],
    'unknown email' => [['email' => 'nobody@example.com']],
]);
