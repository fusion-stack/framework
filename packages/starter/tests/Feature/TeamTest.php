<?php

declare(strict_types=1);

use App\Models\Team;
use FusionStack\Laravel\Auth\ApiKey;

function apiKey(string ...$scopes): string
{
    return ApiKey::issue('Test', array_values($scopes))[1];
}

it('lists teams for a key with teams:read', function (): void {
    Team::factory()->createMany([['name' => 'Beta', 'plan' => 'pro'], ['name' => 'Alpha', 'plan' => 'pro'], ['name' => 'Gamma', 'plan' => 'free']]);

    $this->api()->withKey(apiKey('teams:read'))->getJson('/v1/teams?filter[plan]=pro&sort=name')
        ->assertJsonApiCollection('teams', 2)
        ->assertJsonPath('data.0.attributes.name', 'Alpha')
        ->assertJsonPath('data.1.attributes.name', 'Beta');
});

it('needs a key, and the right scope', function (): void {
    $team = Team::factory()->create();

    $this->api()->getJson('/v1/teams')->assertApiError('unauthenticated', 401);
    $this->api()->withKey(apiKey())->getJson("/v1/teams/{$team->id}")->assertApiError('insufficient_scope', 403);
    $this->api()->withKey(apiKey('teams:read'))->deleteJson("/v1/teams/{$team->id}")->assertApiError('insufficient_scope', 403);

    expect(Team::query()->count())->toBe(1);
});

it('rejects query parameters the endpoint does not allow', function (): void {
    $this->api()->withKey(apiKey('teams:read'))->getJson('/v1/teams?sort=plan')->assertApiError('invalid_sort', 400);
});

it('creates a team on the free plan, once per idempotency key', function (): void {
    $api = $this->api()->withKey(apiKey('teams:write'))->withIdempotencyKey('create-acme');
    $body = ['data' => ['type' => 'teams', 'attributes' => ['name' => 'Acme']]];

    $api->postJson('/v1/teams', $body)
        ->assertCreated()
        ->assertJsonApiResource('teams')
        ->assertJsonPath('data.attributes.plan', 'free');
    $api->postJson('/v1/teams', $body)->assertCreated()->assertIdempotentReplay();

    expect(Team::query()->count())->toBe(1);
});

it('validates a new team', function (): void {
    $this->api()->withKey(apiKey('teams:write'))
        ->postJson('/v1/teams', ['data' => ['type' => 'teams', 'attributes' => ['name' => 'Acme', 'plan' => 'gold']]])
        ->assertApiError('validation_failed', 422)
        ->assertJsonPath('errors.0.source.pointer', '/data/attributes/plan');
});

it('updates only the attributes sent, and deletes a team', function (): void {
    $team = Team::factory()->create(['name' => 'Acme', 'plan' => 'free']);
    $api = $this->api()->withKey(apiKey('teams:write'));

    $api->patchJson("/v1/teams/{$team->id}", ['data' => ['type' => 'teams', 'attributes' => ['plan' => 'pro']]])
        ->assertOk()
        ->assertJsonPath('data.attributes.name', 'Acme')
        ->assertJsonPath('data.attributes.plan', 'pro');

    $api->deleteJson("/v1/teams/{$team->id}")->assertNoContent();
    $api->deleteJson("/v1/teams/{$team->id}")->assertApiError('not_found', 404);
});
