<?php

declare(strict_types=1);

namespace FusionStack\Mcp;

use Illuminate\Support\Facades\Config;
use Laravel\Mcp\Server as McpServer;

/**
 * The MCP server for the API: a tool per endpoint marked #[McpTool], and a read-only resource
 * per endpoint marked #[McpResource].
 */
class Server extends McpServer
{
    protected string $instructions = <<<'MARKDOWN'
        Tools call this API's endpoints. Read-only tools are safe to call freely. Ask the user
        before calling a destructive tool. Errors start with a stable code, such as
        `insufficient_scope`; quote the request ID when reporting a problem.
    MARKDOWN;

    protected function boot(): void
    {
        $name = Config::get('api.mcp.name') ?? Config::get('app.name');
        $this->name = is_string($name) ? $name : $this->name;
        $this->tools = app(ToolRegistry::class)->tools();
        $this->resources = app(ToolRegistry::class)->resources();
    }
}
