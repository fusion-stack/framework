<?php

declare(strict_types=1);

namespace Workbench\Database\Seeders;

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
    }
}
