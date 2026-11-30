<?php

declare(strict_types=1);

namespace Workbench\Database\Factories;

use Illuminate\Database\Eloquent\Factories\Factory;
use Illuminate\Support\Str;
use Workbench\App\Models\Customer;
use Workbench\App\Models\Order;

/**
 * @extends Factory<Order>
 */
final class OrderFactory extends Factory
{
    protected $model = Order::class;

    public function definition(): array
    {
        return [
            'customer_id' => Customer::factory(),
            'reference' => 'ORD-'.Str::upper(Str::random(8)),
            'status' => fake()->randomElement(['pending', 'paid', 'shipped', 'cancelled']),
            'total_cents' => fake()->numberBetween(500, 50_000),
            'currency' => 'GBP',
        ];
    }
}
