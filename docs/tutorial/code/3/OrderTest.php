<?php

declare(strict_types=1);

use App\Models\Order;
use App\Models\Team;

it('places a pending order for a team', function (): void {
    $team = Team::factory()->create();

    $this->api()->postJson('/v1/orders', ['data' => [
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
    $this->api()->postJson('/v1/orders', ['data' => [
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

    $this->api()->getJson('/v1/orders')
        ->assertJsonApiCollection('orders', 2)
        ->assertJsonPath('data.0.id', (string) $new->id)
        ->assertJsonPath('data.1.id', (string) $old->id);
});
