<?php

declare(strict_types=1);

namespace Database\Seeders;

use App\Models\Team;
use App\Models\User;
use Illuminate\Database\Console\Seeds\WithoutModelEvents;
use Illuminate\Database\Seeder;

final class DatabaseSeeder extends Seeder
{
    use WithoutModelEvents;

    public function run(): void
    {
        // Sign in with POST /v1/tokens, or create an API key: php artisan api:key:create.
        User::factory()->create([
            'name' => 'Test User',
            'email' => 'test@example.com',
        ]);

        Team::factory(12)->create();
    }
}
