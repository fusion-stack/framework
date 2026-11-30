<?php

declare(strict_types=1);

namespace FusionStack\Mcp;

use FusionStack\Mcp\Console\ListToolsCommand;
use Illuminate\Support\ServiceProvider;
use Laravel\Mcp\Facades\Mcp;

final class McpServiceProvider extends ServiceProvider
{
    public function register(): void
    {
        $this->mergeConfigFrom(__DIR__.'/../config/api-mcp.php', 'api.mcp');
    }

    public function boot(): void
    {
        $this->publishes([__DIR__.'/../config/api-mcp.php' => $this->app->configPath('api-mcp.php')], 'fusion-stack-mcp-config');

        if ($this->app->runningInConsole()) {
            $this->commands([ListToolsCommand::class]);
        }

        $config = $this->app->make('config');

        if ($config->get('api.mcp.enabled')) {
            $path = $config->get('api.mcp.path');
            $middleware = $config->get('api.mcp.middleware');
            Mcp::web(is_string($path) ? $path : 'mcp', Server::class)
                ->middleware(is_array($middleware) ? array_values(array_filter($middleware, is_string(...))) : [])
                ->name('fusion-stack.mcp');
        }
    }
}
