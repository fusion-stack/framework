<?php

declare(strict_types=1);

use App\Models\Order;

it('shows total from 2027-01-15, and total_cents before', function (): void {
    $order = Order::factory()->create(['total' => 2500]);
    $api = $this->api()->withKey(apiKey('orders:read'));

    $api->version('2027-01-15')->getJson("/v1/orders/{$order->id}")
        ->assertJsonPath('data.attributes.total', 2500)
        ->assertJsonMissingPath('data.attributes.total_cents');

    $api->version('2026-12-01')->getJson("/v1/orders/{$order->id}")
        ->assertJsonPath('data.attributes.total_cents', 2500)
        ->assertJsonMissingPath('data.attributes.total');
});

it('places and filters orders by total from 2027-01-15', function (): void {
    $team = Order::factory()->create(['total' => 900])->team;
    $api = $this->api()->version('2027-01-15')->withKey(apiKey('orders:read', 'orders:write'));

    $api->postJson('/v1/orders', ['data' => [
        'type' => 'orders',
        'attributes' => ['total' => 2500, 'currency' => 'GBP'],
        'relationships' => ['team' => ['data' => ['type' => 'teams', 'id' => (string) $team->id]]],
    ]])->assertCreated()->assertJsonPath('data.attributes.total', 2500);

    $api->getJson('/v1/orders?filter[total][gte]=2000')
        ->assertJsonApiCollection('orders', 1)
        ->assertJsonPath('data.0.attributes.total', 2500);
});
