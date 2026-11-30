<?php

declare(strict_types=1);

namespace FusionStack\Mcp;

use Attribute;

/**
 * Exposes an endpoint as an MCP tool. Nothing is exposed without it.
 *
 *     #[Endpoint('List orders', 'Returns orders for the authenticated account, newest first.')]
 *     #[McpTool(name: 'list_orders')]
 *     public function index(OrderQuery $query) { ... }
 *
 * The tool's description and input schema come from the endpoint's OpenAPI operation, so they
 * are written once. Endpoints that change data must say whether the change is destructive:
 * `destructive: true` for cancelling or deleting, `false` for only adding, such as creating.
 */
#[Attribute(Attribute::TARGET_METHOD | Attribute::TARGET_FUNCTION)]
final readonly class McpTool
{
    public function __construct(
        /** Defaults to the endpoint's summary in snake case, such as `list_orders`. */
        public ?string $name = null,
        /** Defaults to the endpoint's summary and description. */
        public ?string $description = null,
        /** Required for endpoints that are not GET. Clients may ask for confirmation first. */
        public ?bool $destructive = null,
    ) {}
}
