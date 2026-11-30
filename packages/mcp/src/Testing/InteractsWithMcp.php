<?php

declare(strict_types=1);

namespace FusionStack\Mcp\Testing;

use FusionStack\Mcp\ApiTool;
use FusionStack\Mcp\Server;
use FusionStack\Mcp\ToolRegistry;
use InvalidArgumentException;
use Laravel\Mcp\Server\Testing\TestResponse;

/**
 * Call an MCP tool as a client would, and assert on its flattened output:
 *
 *     $this->callMcpTool('list_orders', ['include' => ['customer']], token: $key)
 *         ->assertOk()
 *         ->assertStructuredContentPath('data.0.customer.name', 'Ada');
 */
trait InteractsWithMcp
{
    /**
     * @param  array<string, mixed>  $arguments
     */
    public function callMcpTool(string $name, array $arguments = [], ?string $token = null): TestResponse
    {
        $tool = array_find(app(ToolRegistry::class)->tools(), fn (ApiTool $tool): bool => $tool->name() === $name)
            ?? throw new InvalidArgumentException("No MCP tool is named [{$name}]. Run api:mcp:list to see them.");

        $request = app('request');
        $token === null ? $request->headers->remove('Authorization') : $request->headers->set('Authorization', "Bearer {$token}");

        return Server::tool($tool, $arguments);
    }
}
