<?php

declare(strict_types=1);

namespace Database\Seeders;

use App\Models\Order;
use App\Models\Team;
use Illuminate\Database\Seeder;

/** Two teams with orders whose values are known, to try filters and sorts on. */
final class OrderSeeder extends Seeder
{
    public function run(): void
    {
        $acme = Team::query()->create(['name' => 'Acme Ltd', 'plan' => 'pro']);
        $globex = Team::query()->create(['name' => 'Globex', 'plan' => 'enterprise']);

        foreach ([
            [$acme, 'paid', 4999, 'GBP', 1],
            [$acme, 'shipped', 12000, 'GBP', 2],
            [$acme, 'pending', 1500, 'GBP', 5],
            [$globex, 'cancelled', 800, 'USD', 3],
            [$globex, 'paid', 30500, 'USD', 4],
            [$globex, 'shipped', 7250, 'USD', 6],
        ] as [$team, $status, $total, $currency, $daysAgo]) {
            $order = new Order(['team_id' => $team->id, 'status' => $status, 'total_cents' => $total, 'currency' => $currency]);
            $order->created_at = now()->subDays($daysAgo);
            $order->save();
        }
    }
}
