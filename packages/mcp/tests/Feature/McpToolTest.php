<?php

use FusionStack\Laravel\Auth\ApiKey;
use FusionStack\Laravel\Auth\RequiresScope;
use FusionStack\Laravel\OpenApi\Endpoint;
use FusionStack\Laravel\Tests\Fixtures\Query\Customer;
use FusionStack\Laravel\Tests\Fixtures\Query\Order;
use FusionStack\Laravel\Tests\Fixtures\Query\OrderQuery;
use FusionStack\Laravel\Tests\Fixtures\Query\OrderResource;
use FusionStack\Laravel\Tests\Fixtures\Query\RenameOrderAmountToTotal;
use FusionStack\Mcp\ApiResource;
use FusionStack\Mcp\ApiTool;
use FusionStack\Mcp\McpResource;
use FusionStack\Mcp\McpServiceProvider;
use FusionStack\Mcp\McpTool;
use FusionStack\Mcp\Testing\InteractsWithMcp;
use FusionStack\Mcp\ToolRegistry;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Foundation\Http\FormRequest;
use Illuminate\Http\Request;
use Illuminate\Http\Resources\Json\AnonymousResourceCollection;
use Illuminate\Support\Facades\Log;
use Illuminate\Support\Facades\Route;
use Illuminate\Support\Facades\Schema;
use Monolog\Handler\TestHandler;

uses(InteractsWithMcp::class);

final class AddNoteRequest extends FormRequest
{
    /** @return array<string, string> */
    public function rules(): array
    {
        return ['note' => 'required|string|max:10'];
    }
}

final class McpOrderController
{
    #[McpTool(name: 'list_orders')]
    #[Endpoint('List orders', 'Newest first.')]
    public function index(OrderQuery $query): AnonymousResourceCollection
    {
        return OrderResource::collection($query->paginate());
    }

    #[McpResource(uri: 'api://orders/paid', name: 'paid_orders')]
    #[RequiresScope('orders:read', 'Read orders.')]
    #[Endpoint('Paid orders')]
    public function paid(OrderQuery $query): AnonymousResourceCollection
    {
        return OrderResource::collection(Order::query()->where('status', 'paid')->get());
    }

    // Not marked: never a tool.
    #[Endpoint('Get an order')]
    public function show(OrderQuery $query, string $order): OrderResource
    {
        return new OrderResource($query->find($order));
    }

    #[McpTool(destructive: true)]
    #[RequiresScope('orders:write', 'Change orders.')]
    #[Endpoint('Cancel an order')]
    public function cancel(string $order): OrderResource
    {
        $model = Order::query()->findOrFail($order);
        $model->update(['status' => 'cancelled']);

        return new OrderResource($model);
    }
}

/*
 * 2026-01-01  orders call total `amount`
 * 2026-06-01  latest
 */
beforeEach(function (): void {
    config(['api.versions' => [
        'enabled' => true,
        'latest' => '2026-06-01',
        'changes' => ['2026-01-01' => [], '2026-06-01' => [RenameOrderAmountToTotal::class]],
    ]]);
    $this->artisan('migrate')->run();
    Schema::create('customers', function (Blueprint $table): void {
        $table->id();
        $table->string('name');
        $table->timestamps();
    });
    Schema::create('orders', function (Blueprint $table): void {
        $table->id();
        $table->foreignId('customer_id');
        $table->string('reference');
        $table->string('status');
        $table->integer('total');
        $table->timestamps();
    });
    Customer::query()->create(['name' => 'Ada']);
    Order::query()->create(['customer_id' => 1, 'reference' => 'ORD-1', 'status' => 'paid', 'total' => 300]);
    Order::query()->create(['customer_id' => 1, 'reference' => 'ORD-2', 'status' => 'shipped', 'total' => 500]);
    Order::query()->create(['customer_id' => 1, 'reference' => 'ORD-3', 'status' => 'hidden', 'total' => 900]);

    Route::middleware('fusion-stack')->group(function (): void {
        Route::get('orders', [McpOrderController::class, 'index']);
        Route::get('orders/{order}', [McpOrderController::class, 'show']);
        Route::post('orders/{order}/cancel', [McpOrderController::class, 'cancel']);
        Route::post('echo', #[McpTool(name: 'echo_headers', destructive: false)] #[Endpoint('Echo headers')] fn (Request $request) => [
            'idempotency_key' => $request->header('Idempotency-Key'),
            'api_version' => $request->header('Api-Version'),
        ]);
        Route::get('paid-orders', [McpOrderController::class, 'paid']);
        Route::get('statuses', #[McpResource] #[Endpoint('Order statuses', 'What each status means.')] fn () => ['paid' => 'Paid, not shipped']);
        Route::post('notes', #[McpTool(name: 'add_note', destructive: false)] #[Endpoint('Add a note')] fn (AddNoteRequest $request) => ['note' => $request->validated('note')]);
    });
    // Outside the API pipeline: never a tool, even when marked.
    Route::get('outside', #[McpTool(name: 'outside')] fn () => ['ok' => true]);
});

function mcpTool(string $name): ApiTool
{
    return array_find(app(ToolRegistry::class)->tools(), fn (ApiTool $tool): bool => $tool->name() === $name)
        ?? throw new RuntimeException("No tool [{$name}].");
}

it('exposes only marked API endpoints, with safety annotations from the method', function (): void {
    $tools = collect(app(ToolRegistry::class)->tools())->keyBy(fn (ApiTool $tool): string => $tool->name());

    expect($tools->keys()->all())->toBe(['add_note', 'cancel_an_order', 'echo_headers', 'list_orders'])
        ->and($tools['list_orders']->toArray()['annotations'])->toMatchArray(['readOnlyHint' => true, 'destructiveHint' => false])
        ->and($tools['cancel_an_order']->toArray()['annotations'])->toMatchArray(['readOnlyHint' => false, 'destructiveHint' => true])
        ->and($tools['echo_headers']->toArray()['annotations'])->toMatchArray(['readOnlyHint' => false, 'destructiveHint' => false])
        ->and($tools['list_orders']->description())->toBe("List orders\n\nNewest first.")
        ->and($tools['cancel_an_order']->scopes)->toBe(['orders:write']);
});

it('builds input schemas from the OpenAPI operation, in the tools\' version', function (): void {
    $schema = mcpTool('list_orders')->toArray()['inputSchema'];

    expect(array_keys($schema['properties']))->toEqualCanonicalizing(['include', 'fields', 'filter', 'sort', 'page'])
        ->and($schema['properties']['filter']['properties']['status']['properties'])->toHaveKeys(['eq', 'in'])
        ->and($schema['properties']['filter']['properties']['total']['properties'])->toHaveKeys(['gte', 'lt'])
        ->and($schema['properties']['sort']['items']['enum'])->toContain('total', '-total')
        ->and($schema['properties']['fields']['properties'])->toHaveKeys(['orders', 'customers'])
        ->and(mcpTool('cancel_an_order')->toArray()['inputSchema'])->toMatchArray(['required' => ['order']]);

    config(['api.mcp.version' => '2026-01-01']);
    $old = mcpTool('list_orders')->toArray()['inputSchema']['properties'];

    expect($old['sort']['items']['enum'])->toContain('amount')->not->toContain('total')
        ->and($old['filter']['properties'])->toHaveKey('amount')->not->toHaveKey('total');
});

it('runs tool calls through the API pipeline and flattens the response', function (): void {
    $this->callMcpTool('list_orders', ['include' => ['customer'], 'filter' => ['status' => ['in' => ['paid', 'shipped', 'hidden']]], 'sort' => ['-total'], 'page' => ['size' => 1]])
        ->assertOk()
        ->assertStructuredContentPath('data.0.reference', 'ORD-2')
        ->assertStructuredContentPath('data.0.total', 500)
        ->assertStructuredContentPath('data.0.customer.name', 'Ada')
        ->assertStructuredContentPath('data.0.customer.type', 'customers')
        ->assertStructuredContentPath('data.1', null)
        // A cursor for the next call rather than a URL.
        ->assertStructuredContentPath('next_page.size', '1')
        ->assertStructuredContentPath('next_page.after', fn (mixed $cursor): bool => is_string($cursor) && $cursor !== '');
});

it('speaks the configured version', function (): void {
    config(['api.mcp.version' => '2026-01-01']);

    $this->callMcpTool('list_orders', ['sort' => ['amount']])
        ->assertOk()
        ->assertStructuredContentPath('data.0.amount', 300)
        ->assertStructuredContentPath('data.0.total', null);

    config(['api.mcp.version' => '2025-01-01']);
    expect(fn () => app(ToolRegistry::class)->tools())->toThrow(LogicException::class, 'api.mcp.version [2025-01-01] is not a known API version.');
});

it('applies the caller\'s key and scopes, and reports errors with their code and request ID', function (): void {
    [, $read] = ApiKey::issue('Read', ['orders:read']);
    [, $write] = ApiKey::issue('Write', ['orders:*']);

    $this->callMcpTool('cancel_an_order', ['order' => 1])
        ->assertHasErrors(['unauthenticated: ', 'Request ID: req_']);
    $this->callMcpTool('cancel_an_order', ['order' => 1], token: $read)
        ->assertHasErrors(['insufficient_scope: This request needs the [orders:write] scope.']);
    expect(Order::query()->find(1)->status)->toBe('paid');

    $this->callMcpTool('cancel_an_order', ['order' => 1], token: $write)
        ->assertOk()
        ->assertStructuredContentPath('data.status', 'cancelled');
    expect(Order::query()->find(1)->status)->toBe('cancelled');

    $this->callMcpTool('list_orders', ['include' => ['secrets']])
        ->assertHasErrors(['invalid_include: ', '(include)']);
});

it('sends a new Idempotency-Key with each mutating call, and the tools\' version', function (): void {
    $first = $this->callMcpTool('echo_headers')->assertOk()->assertStructuredContentPath('api_version', '2026-06-01');
    $second = $this->callMcpTool('echo_headers')->assertOk();
    $key = fn ($response): mixed => (fn () => $this->structuredContent())->call($response)['idempotency_key'];

    expect($key($first))->toMatch('/^[0-9a-f-]{36}$/')
        ->and($key($second))->toMatch('/^[0-9a-f-]{36}$/')->not->toBe($key($first));
});

it('sends the body argument as the request body', function (): void {
    expect(mcpTool('add_note')->toArray()['inputSchema'])->toMatchArray(['required' => ['body']])
        ->and(mcpTool('add_note')->toArray()['inputSchema']['properties']['body']['properties'])->toHaveKey('note');

    $this->callMcpTool('add_note', ['body' => ['note' => 'Fragile']])->assertOk()->assertStructuredContentPath('note', 'Fragile');
    $this->callMcpTool('add_note', ['body' => ['note' => 'Far too long']])->assertHasErrors(['validation_failed: ', '(/note)']);
});

it('logs each call and read with its request ID and client', function (): void {
    config(['logging.channels.mcp_test' => ['driver' => 'monolog', 'handler' => TestHandler::class], 'api.mcp.log_channel' => 'mcp_test']);
    [$key, $plain] = ApiKey::issue('Write', ['orders:*']);

    $this->callMcpTool('cancel_an_order', ['order' => 2], token: $plain);

    $records = Log::channel('mcp_test')->getLogger()->getHandlers()[0]->getRecords();
    expect($records)->toHaveCount(1)
        ->and($records[0]->message)->toBe('MCP tool call: cancel_an_order')
        ->and($records[0]->context)->toMatchArray(['tool' => 'cancel_an_order', 'client' => "api_key:{$key->id}", 'status' => 200])
        ->and($records[0]->context['request_id'])->toStartWith('req_');

    $this->readMcpResource('api://orders/paid', token: $plain);

    $records = Log::channel('mcp_test')->getLogger()->getHandlers()[0]->getRecords();
    expect($records)->toHaveCount(2)
        ->and($records[1]->message)->toBe('MCP resource read: api://orders/paid')
        ->and($records[1]->context)->toMatchArray(['resource' => 'api://orders/paid', 'client' => "api_key:{$key->id}", 'status' => 200]);
});

it('requires mutating endpoints to say whether they are destructive, and tool names to be unique', function (): void {
    Route::middleware('fusion-stack')->post('unflagged', #[McpTool] #[Endpoint('Unflagged')] fn () => ['ok' => true]);
    expect(fn () => app(ToolRegistry::class)->tools())->toThrow(LogicException::class, 'POST /unflagged changes data');

    Route::middleware('fusion-stack')->post('unflagged', #[McpTool(name: 'list_orders', destructive: false)] #[Endpoint('Twin')] fn () => ['ok' => true]);
    expect(fn () => app(ToolRegistry::class)->tools())->toThrow(LogicException::class, 'Two endpoints are exposed as the MCP tool [list_orders]');
});

it('exposes marked GET endpoints as resources, with URIs from their paths', function (): void {
    $resources = collect(app(ToolRegistry::class)->resources())->keyBy(fn (ApiResource $resource): string => $resource->uri());

    expect($resources->keys()->all())->toBe(['api://orders/paid', 'api://statuses'])
        ->and($resources['api://statuses']->toArray())->toMatchArray([
            'name' => 'order_statuses', 'title' => 'Order statuses', 'description' => "Order statuses\n\nWhat each status means.", 'mimeType' => 'application/json',
        ])
        ->and($resources['api://orders/paid']->name())->toBe('paid_orders')
        ->and($resources['api://orders/paid']->scopes)->toBe(['orders:read'])
        // A resource is not also a tool.
        ->and(collect(app(ToolRegistry::class)->tools())->map->name()->all())->not->toContain('order_statuses', 'paid_orders');
});

it('reads resources through the API pipeline, flattened, with the caller\'s key', function (): void {
    [, $read] = ApiKey::issue('Read', ['orders:read']);
    [, $other] = ApiKey::issue('Other', ['customers:read']);
    $json = fn ($response): mixed => json_decode((fn () => $this->content())->call($response)[0], true);

    expect($json($this->readMcpResource('api://statuses')->assertOk()))->toBe(['paid' => 'Paid, not shipped']);

    $paid = $json($this->readMcpResource('api://orders/paid', token: $read)->assertOk());
    expect($paid['data'])->toHaveCount(1)
        ->and($paid['data'][0])->toMatchArray(['type' => 'orders', 'reference' => 'ORD-1', 'total' => 300])
        // Flattened: attributes sit on the object, not under `attributes`.
        ->and($paid['data'][0])->not->toHaveKey('attributes');

    $this->readMcpResource('api://orders/paid', token: $other)
        ->assertHasErrors(['insufficient_scope: This request needs the [orders:read] scope.', 'Request ID: req_']);
    $this->readMcpResource('api://orders/paid')->assertHasErrors(['unauthenticated: ']);
});

it('reads resources in the configured version', function (): void {
    config(['api.mcp.version' => '2026-01-01']);
    [, $read] = ApiKey::issue('Read', ['orders:read']);

    $this->readMcpResource('api://orders/paid', token: $read)
        ->assertSee('"amount":300')
        ->assertDontSee('"total"');
});

it('allows only GET endpoints without path parameters as resources, with unique URIs', function (): void {
    Route::middleware('fusion-stack')->get('orders/{order}/lines', #[McpResource] #[Endpoint('Lines')] fn () => []);
    expect(fn () => app(ToolRegistry::class)->resources())->toThrow(LogicException::class, 'GET /orders/{order}/lines cannot be an MCP resource');
});

it('rejects two resources with one URI', function (): void {
    Route::middleware('fusion-stack')->get('more-statuses', #[McpResource(uri: 'api://statuses')] #[Endpoint('More statuses')] fn () => []);
    expect(fn () => app(ToolRegistry::class)->resources())->toThrow(LogicException::class, 'Two endpoints are exposed as the MCP resource [api://statuses]');
});

it('rejects a mutating endpoint as a resource', function (): void {
    Route::middleware('fusion-stack')->post('refresh', #[McpResource] #[Endpoint('Refresh')] fn () => []);
    expect(fn () => app(ToolRegistry::class)->resources())->toThrow(LogicException::class, 'POST /refresh cannot be an MCP resource');
});

it('lists tools and resources with their scopes and safety', function (): void {
    $this->artisan('api:mcp:list')
        ->expectsTable(['Tool', 'Endpoint', 'Safety', 'Scopes'], [
            ['add_note', 'POST /notes', 'additive', '-'],
            ['cancel_an_order', 'POST /orders/{order}/cancel', 'destructive', 'orders:write'],
            ['echo_headers', 'POST /echo', 'additive', '-'],
            ['list_orders', 'GET /orders', 'read-only', '-'],
        ])
        ->expectsTable(['Resource', 'Endpoint', 'Scopes'], [
            ['api://orders/paid', 'GET /paid-orders', 'orders:read'],
            ['api://statuses', 'GET /statuses', '-'],
        ])
        ->expectsOutputToContain('4 tools and 2 resources, speaking API version 2026-06-01.')
        ->assertSuccessful();
});

it('serves the tools over MCP at the configured path', function (): void {
    $headers = ['Accept' => 'application/json, text/event-stream', 'MCP-Protocol-Version' => '2025-06-18'];

    $list = $this->postJson('mcp', ['jsonrpc' => '2.0', 'id' => 1, 'method' => 'tools/list'], $headers)->assertOk();
    expect(collect($list->json('result.tools'))->pluck('name')->all())->toBe(['add_note', 'cancel_an_order', 'echo_headers', 'list_orders']);

    $resources = $this->postJson('mcp', ['jsonrpc' => '2.0', 'id' => 3, 'method' => 'resources/list'], $headers)->assertOk();
    expect(collect($resources->json('result.resources'))->pluck('uri')->all())->toBe(['api://orders/paid', 'api://statuses']);

    $read = $this->postJson('mcp', ['jsonrpc' => '2.0', 'id' => 4, 'method' => 'resources/read', 'params' => ['uri' => 'api://statuses']], $headers)->assertOk();
    expect(json_decode($read->json('result.contents.0.text'), true))->toBe(['paid' => 'Paid, not shipped']);

    $call = $this->postJson('mcp', ['jsonrpc' => '2.0', 'id' => 2, 'method' => 'tools/call', 'params' => ['name' => 'list_orders', 'arguments' => ['sort' => ['total']]]], $headers)->assertOk();
    expect($call->json('result.isError'))->toBeFalse()
        ->and($call->json('result.structuredContent.data.0.reference'))->toBe('ORD-1');
});

it('reads a published config/api-mcp.php', function (): void {
    // Laravel loads the published file as `api-mcp`.
    config(['api-mcp' => ['path' => 'agents', 'log_channel' => false]]);

    (new McpServiceProvider($this->app))->register();

    expect(config('api.mcp'))->toMatchArray(['path' => 'agents', 'log_channel' => false, 'enabled' => true, 'middleware' => []]);
});
