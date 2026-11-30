<?php

declare(strict_types=1);

namespace FusionStack\Mcp\Console;

use FusionStack\Mcp\ApiTool;
use FusionStack\Mcp\ToolRegistry;
use Illuminate\Console\Command;

final class ListToolsCommand extends Command
{
    protected $signature = 'api:mcp:list';

    protected $description = 'List the endpoints exposed as MCP tools, with their scopes and safety';

    public function handle(ToolRegistry $registry): int
    {
        $tools = $registry->tools();

        if ($tools === []) {
            $this->components->info('No endpoints are exposed. Add #[McpTool] to an endpoint to expose it.');

            return self::SUCCESS;
        }

        $version = $registry->version();
        $this->table(['Tool', 'Endpoint', 'Safety', 'Scopes'], array_map(fn (ApiTool $tool): array => [
            $tool->name(),
            "{$tool->method} {$tool->path}",
            $tool->safety(),
            $tool->scopes === [] ? '-' : implode(', ', $tool->scopes),
        ], $tools));
        $this->components->info(count($tools).' tools'.($version === null ? '' : ", speaking API version {$version}").'.');

        return self::SUCCESS;
    }
}
