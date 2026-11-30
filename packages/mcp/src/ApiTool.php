<?php

declare(strict_types=1);

namespace FusionStack\Mcp;

use Laravel\Mcp\Request;
use Laravel\Mcp\Response;
use Laravel\Mcp\ResponseFactory;
use Laravel\Mcp\Server\Tool;

/**
 * One endpoint as an MCP tool, built by ToolRegistry from its route and OpenAPI operation.
 */
final class ApiTool extends Tool
{
    /**
     * @param  string  $path  The route's path, such as `/v1/orders/{order}`.
     * @param  array<string, mixed>  $inputSchema
     * @param  list<string>  $pathParameters
     * @param  list<string>  $queryParameters
     * @param  list<string>  $scopes
     */
    public function __construct(
        private readonly string $toolName,
        private readonly string $toolTitle,
        private readonly string $toolDescription,
        public readonly string $method,
        public readonly string $path,
        public readonly array $inputSchema,
        public readonly array $pathParameters,
        public readonly array $queryParameters,
        /** The request body's content type, or null when the endpoint takes none. */
        public readonly ?string $bodyType,
        public readonly ?bool $destructive,
        public readonly array $scopes,
    ) {}

    public function name(): string
    {
        return $this->toolName;
    }

    public function title(): string
    {
        return $this->toolTitle;
    }

    public function description(): string
    {
        return $this->toolDescription;
    }

    public function readOnly(): bool
    {
        return $this->method === 'GET';
    }

    /** What `api:mcp:list` shows and clients see: read-only, destructive or additive. */
    public function safety(): string
    {
        return match (true) {
            $this->readOnly() => 'read-only',
            $this->destructive === true => 'destructive',
            default => 'additive',
        };
    }

    public function annotations(): array
    {
        return [
            'readOnlyHint' => $this->readOnly(),
            'destructiveHint' => ! $this->readOnly() && $this->destructive === true,
            'openWorldHint' => false,
        ];
    }

    public function toArray(): array
    {
        return [...parent::toArray(), 'inputSchema' => $this->inputSchema];
    }

    public function handle(Request $request, ToolRunner $runner): Response|ResponseFactory
    {
        return $runner->run($this, $request->all());
    }
}
