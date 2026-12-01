<?php

declare(strict_types=1);

use App\Models\Order;
use App\Models\Team;

it('places a pending order for a team', function (): void {
    $team = Team::factory()->create();

    $this->api()->withKey(apiKey('orders:write'))->postJson('/v1/orders', ['data' => [
        'type' => 'orders',
        'attributes' => ['total_cents' => 2500, 'currency' => 'GBP'],
        'relationships' => ['team' => ['data' => ['type' => 'teams', 'id' => (string) $team->id]]],
    ]])
        ->assertCreated()
        ->assertJsonApiResource('orders')
        ->assertJsonPath('data.attributes.status', 'pending');

    expect(Order::query()->sole()->team_id)->toBe($team->id);
});

it('rejects an order in a currency it does not take', function (): void {
    $this->api()->withKey(apiKey('orders:write'))->postJson('/v1/orders', ['data' => [
        'type' => 'orders',
        'attributes' => ['total_cents' => 2500, 'currency' => 'JPY'],
        'relationships' => ['team' => ['data' => ['type' => 'teams', 'id' => (string) Team::factory()->create()->id]]],
    ]])
        ->assertApiError('validation_failed', 422)
        ->assertJsonPath('errors.0.source.pointer', '/data/attributes/currency');

    expect(Order::query()->count())->toBe(0);
});

it('lists orders, newest first', function (): void {
    $old = Order::factory()->create(['created_at' => now()->subDay()]);
    $new = Order::factory()->create();

    $this->api()->withKey(apiKey('orders:read'))->getJson('/v1/orders')
        ->assertJsonApiCollection('orders', 2)
        ->assertJsonPath('data.0.id', (string) $new->id)
        ->assertJsonPath('data.1.id', (string) $old->id);
});

it('filters by status and total, and sorts by total', function (): void {
    Order::factory()->createMany([
        ['status' => 'paid', 'total_cents' => 9000],
        ['status' => 'shipped', 'total_cents' => 6000],
        ['status' => 'paid', 'total_cents' => 4000],
        ['status' => 'pending', 'total_cents' => 8000],
    ]);

    $this->api()->withKey(apiKey('orders:read'))->getJson('/v1/orders?filter[status][in]=paid,shipped&filter[total_cents][gte]=5000&sort=total_cents')
        ->assertJsonApiCollection('orders', 2)
        ->assertJsonPath('data.0.attributes.total_cents', 6000)
        ->assertJsonPath('data.1.attributes.total_cents', 9000);
});

it('includes the team, and rejects what the query does not allow', function (): void {
    Order::factory()->for(Team::factory()->create(['name' => 'Acme Ltd']))->create();

    $this->api()->withKey(apiKey('orders:read'))->getJson('/v1/orders?include=team')
        ->assertJsonPath('data.0.relationships.team.data.type', 'teams')
        ->assertJsonPath('included.0.attributes.name', 'Acme Ltd');

    $this->api()->withKey(apiKey('orders:read'))->getJson('/v1/orders?sort=status')->assertApiError('invalid_sort', 400);
    $this->api()->withKey(apiKey('orders:read'))->getJson('/v1/orders?filter[currency][in]=GBP,USD')->assertApiError('invalid_filter', 400);
});

it('needs a key with the orders scopes', function (): void {
    $order = Order::factory()->create();

    $this->api()->getJson('/v1/orders')->assertApiError('unauthenticated', 401);
    $this->api()->withKey(apiKey('teams:read'))->getJson("/v1/orders/{$order->id}")
        ->assertApiError('insufficient_scope', 403)
        ->assertJsonPath('errors.0.meta.required_scope', 'orders:read');
    $this->api()->withKey(apiKey('orders:read'))->postJson('/v1/orders', ['data' => ['type' => 'orders']])
        ->assertApiError('insufficient_scope', 403);

    expect(Order::query()->count())->toBe(1);
});
