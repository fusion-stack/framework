<?php

declare(strict_types=1);

namespace FusionStack\Mcp\Console;

use FusionStack\Mcp\ApiResource;
use FusionStack\Mcp\ApiTool;
use FusionStack\Mcp\ToolRegistry;
use Illuminate\Console\Command;
use Illuminate\Support\Str;

final class ListToolsCommand extends Command
{
    protected $signature = 'api:mcp:list';

    protected $description = 'List the endpoints exposed as MCP tools and resources, with their scopes and safety';

    public function handle(ToolRegistry $registry): int
    {
        $tools = $registry->tools();
        $resources = $registry->resources();

        if ($tools === [] && $resources === []) {
            $this->components->info('No endpoints are exposed. Add #[McpTool] or #[McpResource] to an endpoint to expose it.');

            return self::SUCCESS;
        }

        if ($tools !== []) {
            $this->table(['Tool', 'Endpoint', 'Safety', 'Scopes'], array_map(fn (ApiTool $tool): array => [
                $tool->name(),
                "{$tool->method} {$tool->path}",
                $tool->safety(),
                self::scopes($tool->scopes),
            ], $tools));
        }

        if ($resources !== []) {
            $this->table(['Resource', 'Endpoint', 'Scopes'], array_map(fn (ApiResource $resource): array => [
                $resource->uri(),
                "GET {$resource->path}",
                self::scopes($resource->scopes),
            ], $resources));
        }

        $version = $registry->version();
        $this->components->info(Str::plural('tool', count($tools), prependCount: true).' and '.Str::plural('resource', count($resources), prependCount: true).($version === null ? '' : ", speaking API version {$version}").'.');

        return self::SUCCESS;
    }

    /**
     * @param  list<string>  $scopes
     */
    private static function scopes(array $scopes): string
    {
        return $scopes === [] ? '-' : implode(', ', $scopes);
    }
}
