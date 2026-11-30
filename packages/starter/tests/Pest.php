<?php

declare(strict_types=1);

use FusionStack\Laravel\Auth\ApiKey;
use FusionStack\Laravel\Testing\InteractsWithApi;
use Illuminate\Foundation\Testing\RefreshDatabase;
use Tests\TestCase;

pest()->extend(TestCase::class)
    ->use(RefreshDatabase::class, InteractsWithApi::class)
    ->in('Feature');

/** A new API key with these scopes. */
function apiKey(string ...$scopes): string
{
    return ApiKey::issue('Test', array_values($scopes))[1];
}
