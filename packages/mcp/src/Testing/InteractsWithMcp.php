<?php

declare(strict_types=1);

namespace FusionStack\Mcp\Testing;

use FusionStack\Mcp\ApiResource;
use FusionStack\Mcp\ApiTool;
use FusionStack\Mcp\Server;
use FusionStack\Mcp\ToolRegistry;
use InvalidArgumentException;
use Laravel\Mcp\Server\Testing\TestResponse;

/**
 * Call an MCP tool or read a resource as a client would, and assert on its flattened output:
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

        $this->withMcpToken($token);

        return Server::tool($tool, $arguments);
    }

    /**
     * Read an MCP resource by its URI, such as `api://v1/order-statuses`.
     */
    public function readMcpResource(string $uri, ?string $token = null): TestResponse
    {
        $resource = array_find(app(ToolRegistry::class)->resources(), fn (ApiResource $resource): bool => $resource->uri() === $uri)
            ?? throw new InvalidArgumentException("No MCP resource has the URI [{$uri}]. Run api:mcp:list to see them.");

        $this->withMcpToken($token);

        return Server::resource($resource);
    }

    private function withMcpToken(?string $token): void
    {
        $request = app('request');
        $token === null ? $request->headers->remove('Authorization') : $request->headers->set('Authorization', "Bearer {$token}");
    }
}
