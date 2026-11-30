<?php

declare(strict_types=1);

namespace FusionStack\Mcp;

use Laravel\Mcp\Response;
use Laravel\Mcp\Server\Resource;

/**
 * One GET endpoint as a read-only MCP resource, built by ToolRegistry from its route and
 * OpenAPI operation.
 */
final class ApiResource extends Resource
{
    public function __construct(
        private readonly string $resourceUri,
        private readonly string $resourceName,
        private readonly string $resourceTitle,
        private readonly string $resourceDescription,
        /** The route's path, such as `/v1/order-statuses`. */
        public readonly string $path,
        /** @var list<string> */
        public readonly array $scopes,
    ) {}

    public function uri(): string
    {
        return $this->resourceUri;
    }

    public function name(): string
    {
        return $this->resourceName;
    }

    public function title(): string
    {
        return $this->resourceTitle;
    }

    public function description(): string
    {
        return $this->resourceDescription;
    }

    public function mimeType(): string
    {
        return 'application/json';
    }

    public function handle(ToolRunner $runner): Response
    {
        return $runner->read($this);
    }
}
