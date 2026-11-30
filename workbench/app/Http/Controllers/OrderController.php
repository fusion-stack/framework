<?php

declare(strict_types=1);

namespace Workbench\App\Http\Controllers;

use FusionStack\Laravel\Auth\RequiresScope;
use FusionStack\Laravel\Caching\CacheControl;
use FusionStack\Laravel\Caching\CacheResponse;
use FusionStack\Laravel\Errors\ApiException;
use FusionStack\Laravel\OpenApi\Endpoint;
use FusionStack\Mcp\McpTool;
use Illuminate\Http\Resources\Json\AnonymousResourceCollection;
use Illuminate\Support\Str;
use Workbench\App\ErrorCode;
use Workbench\App\Http\Queries\OrderQuery;
use Workbench\App\Http\Requests\StoreOrderRequest;
use Workbench\App\Http\Resources\OrderResource;
use Workbench\App\Models\Order;
use Workbench\App\Webhooks\OrderCancelled;
use Workbench\App\Webhooks\OrderCreated;

final class OrderController
{
    // Orders include their customer, so customer changes flush these too.
    #[CacheResponse(ttl: 60, tags: ['orders', 'customers'])]
    #[McpTool(name: 'list_orders')]
    #[Endpoint('List orders', 'Orders, newest first. Filter by status, total or reference, and include each customer.')]
    public function index(OrderQuery $query): AnonymousResourceCollection
    {
        return OrderResource::collection($query->paginate());
    }

    #[CacheControl(maxAge: 30, private: true)]
    #[CacheResponse(ttl: 60, tags: ['orders:{order}', 'customers'])]
    #[McpTool(name: 'get_order')]
    #[Endpoint('Get an order')]
    public function show(OrderQuery $query, string $order): OrderResource
    {
        return new OrderResource($query->find($order));
    }

    #[McpTool(name: 'create_order', destructive: false)]
    #[Endpoint('Create an order', 'Creates a pending order for a customer.')]
    public function store(StoreOrderRequest $request): OrderResource
    {
        $order = Order::query()->create([
            'customer_id' => $request->integer('data.relationships.customer.data.id'),
            'reference' => 'ORD-'.Str::upper(Str::random(8)),
            'status' => 'pending',
            'total_cents' => $request->integer('data.attributes.total_cents'),
            'currency' => $request->string('data.attributes.currency')->upper()->toString(),
        ]);
        OrderCreated::dispatch($order);

        return new OrderResource($order);
    }

    #[RequiresScope('orders:write', 'Change orders, such as cancelling them.')]
    #[McpTool(name: 'cancel_order', destructive: true)]
    #[Endpoint('Cancel an order', 'Only pending and paid orders can be cancelled; others get a 409 order_not_cancellable.')]
    public function cancel(Order $order): OrderResource
    {
        if (! in_array($order->status, ['pending', 'paid'], true)) {
            throw new ApiException(ErrorCode::OrderNotCancellable, "Order {$order->reference} is {$order->status}, so it cannot be cancelled.");
        }

        $order->update(['status' => 'cancelled']);
        OrderCancelled::dispatch($order);

        return new OrderResource($order);
    }
}
