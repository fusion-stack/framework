<?php

declare(strict_types=1);

namespace FusionStack\Mcp;

use FusionStack\Laravel\Auth\ApiClient;
use FusionStack\Laravel\Http\Middleware\RequestId;
use FusionStack\Laravel\Versioning\VersionResolver;
use Illuminate\Contracts\Config\Repository;
use Illuminate\Contracts\Container\Container;
use Illuminate\Contracts\Http\Kernel;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\Facade;
use Illuminate\Support\Facades\Log;
use Illuminate\Support\Str;
use Laravel\Mcp\Response;
use Laravel\Mcp\ResponseFactory;
use Symfony\Component\HttpFoundation\Response as HttpResponse;

/**
 * Runs a tool call as an API request through the HTTP kernel, so the endpoint's middleware
 * (auth, scopes, rate limits, idempotency, versioning) applies exactly as it does to any
 * request. The caller's Authorization header is passed on; mutating calls get a new
 * Idempotency-Key. The response is flattened from JSON:API, and errors become short messages
 * with their code.
 */
final readonly class ToolRunner
{
    public function __construct(
        private Container $container,
        private Repository $config,
        private ToolRegistry $tools,
    ) {}

    /**
     * @param  array<array-key, mixed>  $arguments
     */
    public function run(ApiTool $tool, array $arguments): Response|ResponseFactory
    {
        $outer = $this->container->make('request');
        $request = $this->request($tool, $arguments, $outer);

        $auth = $this->container->make('auth');

        try {
            $response = $this->container->make(Kernel::class)->handle($request);
        } finally {
            // Put the MCP request back, and forget the user the tool call authenticated.
            $this->container->instance('request', $outer);
            Facade::clearResolvedInstance('request');
            $auth->forgetGuards();
        }

        $this->log($tool, $request, $response);

        return $this->toolResponse($response);
    }

    /**
     * @param  array<array-key, mixed>  $arguments
     */
    private function request(ApiTool $tool, array $arguments, Request $outer): Request
    {
        $path = preg_replace_callback('/\{(\w+)\}/', function (array $match) use ($arguments): string {
            $value = $arguments[$match[1]] ?? null;

            return rawurlencode(is_scalar($value) ? (string) $value : '');
        }, $tool->path) ?? $tool->path;

        $query = [];

        foreach ($tool->queryParameters as $name) {
            if (array_key_exists($name, $arguments)) {
                $query = [...$query, ...self::queryValues($name, $arguments[$name])];
            }
        }

        $server = ['HTTP_ACCEPT' => 'application/vnd.api+json', 'HTTP_X_REQUEST_ID' => 'req_'.Str::lower((string) Str::ulid())];
        $authorization = $outer->headers->get('Authorization');

        if (is_string($authorization)) {
            $server['HTTP_AUTHORIZATION'] = $authorization;
        }

        $version = $this->tools->version();

        if ($version !== null) {
            $server['HTTP_'.strtoupper(str_replace('-', '_', VersionResolver::HEADER))] = (string) $version;
        }

        if (! $tool->readOnly()) {
            $server['HTTP_IDEMPOTENCY_KEY'] = (string) Str::uuid();
        }

        $content = null;

        if ($tool->bodyType !== null) {
            $server['CONTENT_TYPE'] = $tool->bodyType;
            $content = json_encode($arguments['body'] ?? new \stdClass, JSON_THROW_ON_ERROR | JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE);
        }

        $url = $outer->getSchemeAndHttpHost().$path.($query === [] ? '' : '?'.http_build_query($query, '', '&', PHP_QUERY_RFC3986));

        return Request::create($url, $tool->method, server: $server, content: $content);
    }

    /**
     * `fields: {orders: [a, b]}` becomes `fields[orders]=a,b`.
     *
     * @return array<string, string>
     */
    private static function queryValues(string $name, mixed $value): array
    {
        if (is_array($value) && ! array_is_list($value)) {
            $values = [];

            foreach ($value as $key => $inner) {
                $values = [...$values, ...self::queryValues("{$name}[{$key}]", $inner)];
            }

            return $values;
        }

        $value = is_array($value) ? implode(',', array_map(fn (mixed $item): string => is_scalar($item) ? (string) $item : '', $value)) : $value;

        return match (true) {
            is_bool($value) => [$name => $value ? 'true' : 'false'],
            is_scalar($value) => [$name => (string) $value],
            default => [],
        };
    }

    private function toolResponse(HttpResponse $response): Response|ResponseFactory
    {
        $content = (string) $response->getContent();
        $body = $content === '' ? null : json_decode($content, true);
        $status = $response->getStatusCode();

        if ($status >= 400) {
            return Response::error(self::errorMessage($status, $body, $response->headers->get(RequestId::HEADER)));
        }

        if (! is_array($body)) {
            return Response::text($content === '' ? "Done ({$status})." : $content);
        }

        if (! Flattener::isJsonApi($body)) {
            if ($body === []) {
                return Response::text("Done ({$status}).");
            }

            /** @var array<string, mixed> $structured */
            $structured = array_is_list($body) ? ['data' => $body] : $body;

            return Response::structured($structured);
        }

        $links = is_array($body['links'] ?? null) ? $body['links'] : [];
        $next = $links['next'] ?? null;

        return Response::structured(array_filter([
            'data' => Flattener::flatten($body),
            'meta' => is_array($body['meta'] ?? null) && $body['meta'] !== [] ? $body['meta'] : null,
            // A cursor or page number for the next call, rather than a URL the client cannot call.
            'next_page' => is_string($next) ? self::nextPage($next) : null,
        ], fn (mixed $value): bool => $value !== null) + ['data' => null]);
    }

    /**
     * @return array<string, string>|null
     */
    private static function nextPage(string $url): ?array
    {
        parse_str((string) parse_url($url, PHP_URL_QUERY), $query);
        $page = $query['page'] ?? null;

        if (! is_array($page)) {
            return null;
        }

        $values = [];

        foreach ($page as $key => $value) {
            $values[(string) $key] = is_scalar($value) ? (string) $value : '';
        }

        return $values;
    }

    private static function errorMessage(int $status, mixed $body, ?string $requestId): string
    {
        $errors = is_array($body) && is_array($body['errors'] ?? null) ? $body['errors'] : [];
        $messages = [];

        foreach ($errors as $error) {
            if (! is_array($error)) {
                continue;
            }

            $code = is_string($error['code'] ?? null) ? $error['code'] : 'http_error';
            $detail = $error['detail'] ?? $error['title'] ?? null;
            $source = is_array($error['source'] ?? null) ? $error['source'] : [];
            $where = $source['pointer'] ?? $source['parameter'] ?? $source['header'] ?? null;
            $messages[] = $code.(is_string($detail) ? ": {$detail}" : '').(is_string($where) ? " ({$where})" : '');
        }

        $message = $messages === [] ? "http_error: the API responded with {$status}." : implode("\n", $messages);

        return $message.($requestId === null ? '' : "\nRequest ID: {$requestId}");
    }

    private function log(ApiTool $tool, Request $request, HttpResponse $response): void
    {
        $channel = $this->config->get('api.mcp.log_channel');

        if ($channel === false) {
            return;
        }

        Log::channel(is_string($channel) ? $channel : null)->info("MCP tool call: {$tool->name()}", [
            'tool' => $tool->name(),
            'request_id' => $response->headers->get(RequestId::HEADER) ?? $request->headers->get(RequestId::HEADER),
            'client' => ApiClient::current($request)?->id,
            'status' => $response->getStatusCode(),
        ]);
    }
}
