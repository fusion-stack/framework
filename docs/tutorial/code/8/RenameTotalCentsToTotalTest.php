<?php

declare(strict_types=1);

use App\Api\Versions\RenameTotalCentsToTotal;
use FusionStack\Laravel\Testing\TransformsVersionChanges;

// Version changes are plain array transforms, so they are tested without the app.
uses(TransformsVersionChanges::class);

it('shows older clients total_cents instead of total', function (): void {
    $order = ['data' => ['id' => '1', 'type' => 'orders', 'attributes' => ['status' => 'paid', 'total' => 2500, 'currency' => 'GBP']]];

    $old = $this->assertRoundTrip(new RenameTotalCentsToTotal, $order);

    expect($old['data']['attributes'])->toBe(['status' => 'paid', 'total_cents' => 2500, 'currency' => 'GBP']);
});

it('accepts total_cents from older clients', function (): void {
    $payload = $this->upgradeRequest(new RenameTotalCentsToTotal, ['data' => ['type' => 'orders', 'attributes' => ['total_cents' => 2500, 'currency' => 'GBP']]]);

    expect($payload['data']['attributes'])->toBe(['total' => 2500, 'currency' => 'GBP']);
});
