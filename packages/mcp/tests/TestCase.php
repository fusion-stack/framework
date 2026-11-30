<?php

declare(strict_types=1);

namespace FusionStack\Mcp\Tests;

use FusionStack\Laravel\ApiServiceProvider;
use FusionStack\Mcp\McpServiceProvider;
use Laravel\Mcp\Server\McpServiceProvider as LaravelMcpServiceProvider;
use Orchestra\Testbench\TestCase as Orchestra;

abstract class TestCase extends Orchestra
{
    protected function getPackageProviders($app): array
    {
        return [ApiServiceProvider::class, LaravelMcpServiceProvider::class, McpServiceProvider::class];
    }
}
