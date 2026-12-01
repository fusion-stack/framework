<?php

declare(strict_types=1);

namespace Database\Factories;

use App\Models\Order;
use App\Models\Team;
use Illuminate\Database\Eloquent\Factories\Factory;

/** @extends Factory<Order> */
final class OrderFactory extends Factory
{
    public function definition(): array
    {
        return [
            'team_id' => Team::factory(),
            'status' => fake()->randomElement(Order::STATUSES),
            'total_cents' => fake()->numberBetween(500, 50000),
            'currency' => fake()->randomElement(Order::CURRENCIES),
        ];
    }
}
