<?php

declare(strict_types=1);

namespace FusionStack\Mcp;

use Attribute;

/**
 * Exposes a GET endpoint without path parameters as a read-only MCP resource, for reference data
 * clients load once rather than call for, such as order statuses or a product catalogue:
 *
 *     #[Endpoint('List order statuses')]
 *     #[McpResource]
 *     public function statuses() { ... }
 *
 * Reading it requests the endpoint through the API pipeline, as a tool call does, and returns
 * the response flattened, as JSON.
 */
#[Attribute(Attribute::TARGET_METHOD | Attribute::TARGET_FUNCTION)]
final readonly class McpResource
{
    public function __construct(
        /** Defaults to `api://` and the endpoint's path, such as `api://v1/order-statuses`. */
        public ?string $uri = null,
        /** Defaults to the endpoint's summary in snake case. */
        public ?string $name = null,
        /** Defaults to the endpoint's summary and description. */
        public ?string $description = null,
    ) {}
}
