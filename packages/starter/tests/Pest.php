<?php

declare(strict_types=1);

use FusionStack\Laravel\Testing\InteractsWithApi;
use Illuminate\Foundation\Testing\RefreshDatabase;
use Tests\TestCase;

pest()->extend(TestCase::class)
    ->use(RefreshDatabase::class, InteractsWithApi::class)
    ->in('Feature');
