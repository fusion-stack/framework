<?php

declare(strict_types=1);

/*
|--------------------------------------------------------------------------
| MCP server (merged into config('api.mcp'))
|--------------------------------------------------------------------------
|
| Serves the endpoints marked #[McpTool] as MCP tools at `path`. Each tool
| call runs through the full API pipeline with the caller's Authorization
| header, so API keys, scopes, rate limits and idempotency apply as they
| do to any request. Add `middleware` such as `auth:sanctum` or laravel/mcp's
| OAuth to authenticate the MCP connection itself.
|
| Tools speak `version`, or the latest version when it is null. Each call is
| logged to `log_channel` (null for the default channel, false for none).
|
*/

return [
    'enabled' => true,
    'path' => 'mcp',
    'middleware' => [],
    'name' => null,
    'version' => null,
    'log_channel' => null,
];
