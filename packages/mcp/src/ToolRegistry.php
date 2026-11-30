<?php

declare(strict_types=1);

namespace FusionStack\Mcp;

use Closure;
use FusionStack\Laravel\OpenApi\Generator;
use FusionStack\Laravel\Versioning\ApiVersion;
use FusionStack\Laravel\Versioning\VersionRegistry;
use Illuminate\Contracts\Config\Repository;
use Illuminate\Contracts\Container\Container;
use Illuminate\Routing\Route;
use Illuminate\Routing\Router;
use Illuminate\Support\Str;
use LogicException;
use ReflectionFunction;
use ReflectionMethod;
use stdClass;

/**
 * Builds a tool for each `fusion-stack` route marked #[McpTool], and a resource for each marked
 * #[McpResource], from the endpoint's OpenAPI operation in the tools' version: its summary and
 * description, path and query parameters, and request body. Routes the version does not have
 * are left out.
 */
final class ToolRegistry
{
    public function __construct(
        private readonly Router $router,
        private readonly Container $container,
        private readonly Repository $config,
        private readonly Generator $generator,
    ) {}

    /** The version tools speak: `api.mcp.version`, or the latest. Null while versioning is off. */
    public function version(): ?ApiVersion
    {
        if (! $this->config->get('api.versions.enabled')) {
            return null;
        }

        $registry = $this->container->make(VersionRegistry::class);
        $configured = $this->config->get('api.mcp.version');
        $requested = is_string($configured) ? ApiVersion::parse($configured) : null;

        if (is_string($configured) && ($requested === null || $registry->find($requested) === null)) {
            throw new LogicException("api.mcp.version [{$configured}] is not a known API version.");
        }

        return $requested === null ? $registry->latest : $registry->find($requested);
    }

    /**
     * @return list<ApiTool>
     */
    public function tools(): array
    {
        $tools = [];

        foreach ($this->operations(McpTool::class) as [$attribute, $method, $path, $operation]) {
            $tools[] = $this->tool($attribute, $method, $path, $operation);
        }

        $names = array_map(fn (ApiTool $tool): string => $tool->name(), $tools);

        foreach (array_count_values($names) as $name => $count) {
            if ($count > 1) {
                throw new LogicException("Two endpoints are exposed as the MCP tool [{$name}]. Give one a name with #[McpTool(name: ...)].");
            }
        }

        usort($tools, fn (ApiTool $a, ApiTool $b): int => strcmp($a->name(), $b->name()));

        return $tools;
    }

    /**
     * @return list<ApiResource>
     */
    public function resources(): array
    {
        $resources = [];

        foreach ($this->operations(McpResource::class) as [$attribute, $method, $path, $operation]) {
            if ($method !== 'GET' || str_contains($path, '{')) {
                throw new LogicException("{$method} {$path} cannot be an MCP resource: resources are GET endpoints without path parameters. Use #[McpTool] instead.");
            }

            $summary = is_string($operation['summary'] ?? null) ? $operation['summary'] : "GET {$path}";
            $details = is_string($operation['description'] ?? null) ? $operation['description'] : '';
            $scopes = $operation['x-required-scopes'] ?? [];

            $resources[] = new ApiResource(
                resourceUri: $attribute->uri ?? 'api://'.ltrim($path, '/'),
                resourceName: $attribute->name ?? Str::snake(preg_replace('/[^A-Za-z0-9]+/', ' ', $summary) ?? $summary),
                resourceTitle: $summary,
                resourceDescription: $attribute->description ?? trim($summary.($details === '' ? '' : "\n\n{$details}")),
                path: $path,
                scopes: is_array($scopes) ? array_values(array_filter($scopes, is_string(...))) : [],
            );
        }

        foreach (array_count_values(array_map(fn (ApiResource $resource): string => $resource->uri(), $resources)) as $uri => $count) {
            if ($count > 1) {
                throw new LogicException("Two endpoints are exposed as the MCP resource [{$uri}]. Give one a uri with #[McpResource(uri: ...)].");
            }
        }

        usort($resources, fn (ApiResource $a, ApiResource $b): int => strcmp($a->uri(), $b->uri()));

        return $resources;
    }

    /**
     * The OpenAPI operations, in the tools' version, of the `fusion-stack` routes whose action
     * carries $class. Routes the version does not have are left out.
     *
     * @template T of McpTool|McpResource
     *
     * @param  class-string<T>  $class
     * @return list<array{T, string, string, array<array-key, mixed>}>
     */
    private function operations(string $class): array
    {
        $marked = [];

        foreach ($this->router->getRoutes()->getRoutes() as $route) {
            $attribute = in_array('fusion-stack', $route->gatherMiddleware(), true) ? self::attribute($route, $class) : null;

            if ($attribute !== null) {
                $marked[] = [$route, $attribute];
            }
        }

        if ($marked === []) {
            return [];
        }

        $paths = $this->generator->generate($this->version())['paths'];
        $paths = is_array($paths) ? $paths : [];
        $operations = [];

        foreach ($marked as [$route, $attribute]) {
            $path = '/'.ltrim(str_replace('?}', '}', $route->uri()), '/');

            foreach (array_diff($route->methods(), ['HEAD']) as $method) {
                $byMethod = $paths[$path] ?? null;
                $operation = is_array($byMethod) ? ($byMethod[strtolower($method)] ?? null) : null;

                if (is_array($operation)) {
                    $operations[] = [$attribute, $method, $path, $operation];
                }
            }
        }

        return $operations;
    }

    /**
     * @param  array<array-key, mixed>  $operation
     */
    private function tool(McpTool $attribute, string $method, string $path, array $operation): ApiTool
    {
        if ($method !== 'GET' && $attribute->destructive === null) {
            throw new LogicException("{$method} {$path} changes data, so its #[McpTool] must say whether it is destructive: destructive: true for changes such as cancelling or deleting, false for ones that only add.");
        }

        $summary = is_string($operation['summary'] ?? null) ? $operation['summary'] : "{$method} {$path}";
        $details = is_string($operation['description'] ?? null) ? $operation['description'] : '';
        $operationId = is_string($operation['operationId'] ?? null) ? $operation['operationId'] : $summary;
        $name = $attribute->name ?? Str::snake(preg_replace('/[^A-Za-z0-9]+/', ' ', isset($operation['summary']) ? $summary : $operationId) ?? $summary);
        $scopes = $operation['x-required-scopes'] ?? [];

        [$schema, $pathParameters, $queryParameters, $bodyType] = self::input($operation);

        return new ApiTool(
            toolName: Str::of($name)->replaceMatches('/[^A-Za-z0-9_-]+/', '_')->trim('_')->limit(64, '')->toString(),
            toolTitle: $summary,
            toolDescription: $attribute->description ?? trim($summary.($details === '' ? '' : "\n\n{$details}")),
            method: $method,
            path: $path,
            inputSchema: $schema,
            pathParameters: $pathParameters,
            queryParameters: $queryParameters,
            bodyType: $bodyType,
            destructive: $attribute->destructive,
            scopes: is_array($scopes) ? array_values(array_filter($scopes, is_string(...))) : [],
        );
    }

    /**
     * The tool's input schema. Query parameters nest by their brackets, so `fields[orders]`
     * becomes `fields.orders` and `filter[status][in]` becomes `filter.status.in`; a filter
     * without an operator is `filter.status.eq`. The request body is `body`.
     *
     * @param  array<array-key, mixed>  $operation
     * @return array{array<string, mixed>, list<string>, list<string>, ?string}
     */
    private static function input(array $operation): array
    {
        $properties = [];
        $required = [];
        $pathParameters = [];
        $queryParameters = [];

        foreach (is_array($operation['parameters'] ?? null) ? $operation['parameters'] : [] as $parameter) {
            if (! is_array($parameter) || ! is_string($parameter['name'] ?? null)) {
                continue;
            }

            $name = $parameter['name'];
            $schema = is_array($parameter['schema'] ?? null) ? $parameter['schema'] : ['type' => 'string'];
            unset($schema['example']);

            if (is_string($parameter['description'] ?? null)) {
                $schema['description'] = $parameter['description'];
            }

            if (($parameter['in'] ?? null) === 'path') {
                $properties[$name] = ['type' => ['string', 'integer'], 'description' => $schema['description'] ?? "The {$name}'s ID."];
                $required[] = $name;
                $pathParameters[] = $name;
            } elseif (($parameter['in'] ?? null) === 'query' && preg_match('/\A([^\[\]]+)((?:\[[^\[\]]+\])*)\z/', $name, $matches) === 1) {
                $segments = [$matches[1], ...($matches[2] === '' ? [] : explode('][', trim($matches[2], '[]')))];

                if ($segments[0] === 'filter' && count($segments) === 2) {
                    $segments[] = 'eq';
                }

                $properties = self::nest($properties, $segments, $schema);
                $queryParameters[] = $segments[0];
            }
        }

        $requestBody = is_array($operation['requestBody'] ?? null) ? $operation['requestBody'] : [];
        $content = is_array($requestBody['content'] ?? null) ? $requestBody['content'] : [];
        $bodyType = array_key_first($content);

        if (is_string($bodyType)) {
            $media = is_array($content[$bodyType] ?? null) ? $content[$bodyType] : [];
            $body = is_array($media['schema'] ?? null) ? $media['schema'] : ['type' => 'object'];
            $properties['body'] = [...$body, 'description' => 'The request body, as '.$bodyType.'.'];
            $required[] = 'body';
        }

        return [
            array_filter(['type' => 'object', 'properties' => $properties === [] ? new stdClass : $properties, 'required' => $required]),
            $pathParameters,
            array_values(array_unique($queryParameters)),
            is_string($bodyType) ? $bodyType : null,
        ];
    }

    /**
     * @param  array<string, mixed>  $properties
     * @param  non-empty-list<string>  $segments
     * @param  array<array-key, mixed>  $schema
     * @return array<string, mixed>
     */
    private static function nest(array $properties, array $segments, array $schema): array
    {
        $head = array_shift($segments);

        if ($segments === []) {
            $properties[$head] = $schema;

            return $properties;
        }

        $object = is_array($properties[$head] ?? null) ? $properties[$head] : ['type' => 'object', 'properties' => []];
        /** @var array<string, mixed> $children */
        $children = is_array($object['properties'] ?? null) ? $object['properties'] : [];
        $object['properties'] = self::nest($children, $segments, $schema);
        $properties[$head] = $object;

        return $properties;
    }

    /**
     * @template T of object
     *
     * @param  class-string<T>  $class
     * @return T|null
     */
    private static function attribute(Route $route, string $class): ?object
    {
        $uses = $route->getAction('uses');
        $controller = $route->getControllerClass();
        $reflection = match (true) {
            $uses instanceof Closure => new ReflectionFunction($uses),
            $controller !== null && method_exists($controller, $route->getActionMethod()) => new ReflectionMethod($controller, $route->getActionMethod()),
            default => null,
        };

        return ($reflection?->getAttributes($class)[0] ?? null)?->newInstance();
    }
}
