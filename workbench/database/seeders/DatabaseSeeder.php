<?php

declare(strict_types=1);

namespace Workbench\Database\Seeders;

use FusionStack\Laravel\Auth\ApiKey;
use FusionStack\Laravel\Webhooks\WebhookEndpoint;
use Illuminate\Database\Seeder;
use Workbench\App\Models\Customer;
use Workbench\App\Models\Order;

final class DatabaseSeeder extends Seeder
{
    public function run(): void
    {
        Customer::factory()
            ->count(5)
            ->has(Order::factory()->count(3))
            ->create();

        // Fixed states for the request console's cancel examples.
        Order::query()->whereKey(1)->update(['status' => 'shipped']);
        Order::query()->whereKey(2)->update(['status' => 'pending']);

        // Keys with fixed values for the request console. Real keys come from ApiKey::issue().
        foreach ([
            'fs_test_playground_read' => ['Read only', ['orders:read', 'customers:read'], '2026-11-30.atlas', null],
            'fs_test_playground_write' => ['Read and write', ['orders:*', 'customers:*'], '2026-11-30.atlas', null],
            'fs_test_playground_pinned' => ['Pinned to 2026-06-01', ['*'], '2026-06-01', null],
            'fs_test_playground_sandbox' => ['Sandbox tier: 3 requests a minute', ['*'], '2026-11-30.atlas', 'sandbox'],
        ] as $plain => [$name, $scopes, $version, $tier]) {
            (new ApiKey(['name' => $name, 'prefix' => ApiKey::TEST_PREFIX, 'hint' => substr($plain, -4), 'scopes' => $scopes, 'version' => $version, 'rate_limit_tier' => $tier]))
                ->forceFill(['token_hash' => hash('sha256', $plain)])
                ->save();
        }

        // Endpoints on the playground's own receiver (routes/api.php), which checks signatures.
        // The queue is sync, so creating or cancelling an order delivers straight away.
        WebhookEndpoint::register('http://127.0.0.1:8000/webhooks/receiver/1', ['order.*'], attributes: ['description' => 'Latest version, every order event']);
        WebhookEndpoint::register('http://127.0.0.1:8000/webhooks/receiver/2', ['order.cancelled'], '2026-06-01', ['description' => 'Pinned to 2026-06-01, cancellations only']);
    }
}
