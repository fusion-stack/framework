<?php

declare(strict_types=1);

use App\Api\Versions\RenameTierToPlan;
use FusionStack\Laravel\Testing\TransformsVersionChanges;

// Version changes are plain array transforms, so they are tested without the app.
uses(TransformsVersionChanges::class);

it('shows older clients tier instead of plan', function (): void {
    $team = ['data' => ['id' => '1', 'type' => 'teams', 'attributes' => ['name' => 'Acme', 'plan' => 'pro']]];

    $old = $this->assertRoundTrip(new RenameTierToPlan, $team);

    expect($old['data']['attributes'])->toBe(['name' => 'Acme', 'tier' => 'pro']);
});

it('accepts tier from older clients', function (): void {
    $payload = $this->upgradeRequest(new RenameTierToPlan, ['data' => ['type' => 'teams', 'attributes' => ['tier' => 'free']]]);

    expect($payload['data']['attributes'])->toBe(['plan' => 'free']);
});
