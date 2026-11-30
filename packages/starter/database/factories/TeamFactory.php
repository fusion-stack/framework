<?php

declare(strict_types=1);

namespace Database\Factories;

use App\Models\Team;
use Illuminate\Database\Eloquent\Factories\Factory;

/**
 * Also used for the examples in the API reference.
 *
 * @extends Factory<Team>
 */
final class TeamFactory extends Factory
{
    public function definition(): array
    {
        return [
            'name' => fake()->company(),
            'plan' => fake()->randomElement(Team::PLANS),
        ];
    }
}
