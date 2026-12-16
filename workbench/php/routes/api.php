<?php

use FusionStack\Laravel\Auth\ApiClient;
use FusionStack\Laravel\Caching\CacheKey;
use FusionStack\Laravel\Http\ApiResponse;
use FusionStack\Laravel\OpenApi\Changelog;
use FusionStack\Laravel\OpenApi\Endpoint;
use FusionStack\Laravel\OpenApi\Generator;
use FusionStack\Laravel\Versioning\ApiVersion;
use FusionStack\Laravel\Versioning\VersionRegistry;
use FusionStack\Laravel\Webhooks\Signer;
use FusionStack\Laravel\Webhooks\WebhookDelivery;
use FusionStack\Laravel\Webhooks\WebhookEndpoint;
use FusionStack\Mcp\McpResource;
use Illuminate\Auth\AuthenticationException;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\Cache;
use Illuminate\Support\Facades\Route;
use Workbench\App\Http\Controllers\CustomerController;
use Workbench\App\Http\Controllers\OrderController;
use Workbench\App\Http\Requests\OrderTotalsRequest;
use Workbench\App\Http\Requests\ResendConfirmationRequest;
use Workbench\App\Http\Resources\OrderResource;
use Workbench\App\Models\Customer;
use Workbench\App\Models\Order;

/*
|--------------------------------------------------------------------------
| Playground API
|--------------------------------------------------------------------------
|
| A small example API built with fusion-stack/laravel, for trying package
| features by hand. Add routes here as features land. Routes are mounted
| under /v1, as the spec recommends for real projects.
|
*/

// Request console for sending requests to this API from a browser.
Route::get('/', fn () => response()->file(dirname(__DIR__).'/resources/console.html'));

// The OpenAPI document, as `php artisan api:openapi` generates it. ?version=2026-06-01 for an older version.
Route::get('openapi.json', function (Request $request, Generator $generator, VersionRegistry $versions) {
    $requested = ApiVersion::parse($request->string('version', (string) $versions->latest)->toString());
    $version = $requested === null ? null : $versions->find($requested);

    return $version === null
        ? response()->json(['message' => 'Unknown version. Run api:version:list to see the versions.'], 404)
        : response()->json($generator->generate($version), options: JSON_UNESCAPED_SLASHES | JSON_PRETTY_PRINT);
});

// The changelog, as `php artisan api:changelog` generates it.
Route::get('changelog.md', fn (Changelog $changelog) => response($changelog->markdown(), headers: ['Content-Type' => 'text/markdown; charset=utf-8']));

// A webhook receiver, as an app consuming this API would write one: it checks the signature
// with the endpoint's secret and keeps the last 20 events it accepted.
Route::post('webhooks/receiver/{endpoint}', function (Request $request, WebhookEndpoint $endpoint) {
    if (! Signer::verify($request->getContent(), $request->header(Signer::HEADER), $endpoint->secret)) {
        return response()->json(['message' => 'Invalid signature.'], 400);
    }

    $received = Cache::get('playground.webhooks', []);
    array_unshift($received, ['endpoint' => $endpoint->id, 'webhook_id' => $request->header('Webhook-Id'), 'body' => $request->json()->all()]);
    Cache::forever('playground.webhooks', array_slice($received, 0, 20));

    return response()->noContent();
});

// The webhook endpoints, their latest deliveries, and what the receiver accepted.
Route::get('webhooks', fn () => response()->json([
    'endpoints' => WebhookEndpoint::query()->get(),
    'deliveries' => WebhookDelivery::query()->latest('id')->limit(10)->get()->makeHidden('payload'),
    'received' => Cache::get('playground.webhooks', []),
], options: JSON_UNESCAPED_SLASHES));

Route::prefix('v1')->middleware('fusion-stack')->group(function (): void {
    Route::get('customers', [CustomerController::class, 'index'])->middleware('cache-control:private,max-age=10');
    Route::post('customers', [CustomerController::class, 'store']);
    Route::get('customers/{customer}', [CustomerController::class, 'show']);
    Route::get('customers/{customer}/orders', fn (Customer $customer) => OrderResource::collection($customer->orders()->latest('id')->cursorPaginate(25)))
        ->name('customers.orders');

    // The cache key for this request: try reordering include, fields or query parameters.
    Route::get('cache-key', fn (Request $request) => ['key' => (string) CacheKey::for($request), 'parts' => CacheKey::for($request)->parts()]);

    // The request's client. The route turns guests away itself, after the idempotency key is looked
    // up, to show that a 401 is not stored: send it twice with one Idempotency-Key.
    Route::post('whoami', #[Endpoint('Who am I', 'The client the request is authenticated as.')] fn (Request $request) => [
        'client' => (ApiClient::current($request) ?? throw new AuthenticationException('Authenticate to use this endpoint.'))->id,
    ])->name('whoami');

    // Reference data for MCP clients to load once: see php artisan api:mcp:list.
    Route::get('order-statuses', #[McpResource] #[Endpoint('Order statuses', 'Every status an order can have, in fulfilment order, and what it means.')] fn () => [
        'data' => [
            ['status' => 'pending', 'description' => 'Placed, awaiting payment', 'cancellable' => true],
            ['status' => 'paid', 'description' => 'Paid, not yet shipped', 'cancellable' => true],
            ['status' => 'shipped', 'description' => 'Handed to the courier', 'cancellable' => false],
            ['status' => 'cancelled', 'description' => 'Cancelled before shipping', 'cancellable' => false],
        ],
    ])->name('order-statuses');

    Route::get('orders', [OrderController::class, 'index']);
    Route::post('orders', [OrderController::class, 'store']);
    // A GET action endpoint whose ApiRequest rules are query parameters: ?statuses=paid,shipped&min_total_cents=1000.
    Route::get('order-totals', #[Endpoint('Order totals', 'The number and total of orders matching the query parameters.')] function (OrderTotalsRequest $request) {
        $orders = Order::query()
            ->when($request->validated('statuses'), fn ($query, array $statuses) => $query->whereIn('status', $statuses))
            ->where('total_cents', '>=', $request->validated('min_total_cents', 0));

        return ['count' => $orders->count(), 'total_cents' => (int) $orders->sum('total_cents')];
    })->name('order-totals');
    Route::get('orders/{order}', [OrderController::class, 'show']);
    Route::post('orders/{order}/cancel', [OrderController::class, 'cancel']);
    // A plain action endpoint: ApiRequest validation and ApiResponse helpers.
    Route::post('orders/{order}/resend-confirmation', #[Endpoint('Resend the confirmation email')] fn (ResendConfirmationRequest $request, Order $order) => ApiResponse::accepted(
        ['status' => 'queued', 'to' => $request->validated('email', 'customer@example.test')],
        location: url("/v1/orders/{$order->getKey()}"),
    ))->name('orders.resend-confirmation');
    // Endpoint-level version changes: see the Versioning classes registered in WorkbenchServiceProvider.
    Route::get('orders/{order}/summary', fn (Order $order) => ['reference' => $order->reference, 'total_cents' => $order->total_cents])
        ->name('orders.summary');
    Route::get('orders/{order}/receipt', fn (Order $order) => ['reference' => $order->reference, 'lines' => [['description' => 'Order total', 'amount_cents' => $order->total_cents]]])
        ->name('orders.receipt');
    // Frozen for versions before 2026-11-30.atlas: see Http/Controllers/Legacy/OrderInvoiceController.
    Route::get('orders/{order}/invoice', fn (Order $order) => [
        'reference' => $order->reference,
        'lines' => [['description' => 'Order total', 'net_cents' => intdiv($order->total_cents * 5, 6), 'tax_cents' => $order->total_cents - intdiv($order->total_cents * 5, 6)]],
        'served_by' => 'current route',
    ])->name('orders.invoice');
});
