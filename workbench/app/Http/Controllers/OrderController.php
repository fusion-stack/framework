<?php

declare(strict_types=1);

namespace Workbench\App\Http\Controllers;

use FusionStack\Laravel\Auth\RequiresScope;
use FusionStack\Laravel\Caching\CacheControl;
use FusionStack\Laravel\Caching\CacheResponse;
use FusionStack\Laravel\Errors\ApiException;
use Illuminate\Http\Request;
use Illuminate\Http\Resources\Json\AnonymousResourceCollection;
use Illuminate\Support\Str;
use Workbench\App\ErrorCode;
use Workbench\App\Http\Queries\OrderQuery;
use Workbench\App\Http\Resources\OrderResource;
use Workbench\App\Models\Order;

final class OrderController
{
    // Orders include their customer, so customer changes flush these too.
    #[CacheResponse(ttl: 60, tags: ['orders', 'customers'])]
    public function index(OrderQuery $query): AnonymousResourceCollection
    {
        return OrderResource::collection($query->paginate());
    }

    #[CacheControl(maxAge: 30, private: true)]
    #[CacheResponse(ttl: 60, tags: ['orders:{order}', 'customers'])]
    public function show(OrderQuery $query, string $order): OrderResource
    {
        return new OrderResource($query->find($order));
    }

    public function store(Request $request): OrderResource
    {
        $request->validate([
            'data.type' => ['required', 'in:orders'],
            'data.attributes.total_cents' => ['required', 'integer', 'min:0'],
            'data.attributes.currency' => ['required', 'string', 'size:3'],
            'data.relationships.customer.data.id' => ['required', 'exists:customers,id'],
        ]);

        $order = Order::query()->create([
            'customer_id' => $request->integer('data.relationships.customer.data.id'),
            'reference' => 'ORD-'.Str::upper(Str::random(8)),
            'status' => 'pending',
            'total_cents' => $request->integer('data.attributes.total_cents'),
            'currency' => $request->string('data.attributes.currency')->upper()->toString(),
        ]);

        return new OrderResource($order);
    }

    #[RequiresScope('orders:write', 'Change orders, such as cancelling them.')]
    public function cancel(Order $order): OrderResource
    {
        if (! in_array($order->status, ['pending', 'paid'], true)) {
            throw new ApiException(ErrorCode::OrderNotCancellable, "Order {$order->reference} is {$order->status}, so it cannot be cancelled.");
        }

        $order->update(['status' => 'cancelled']);

        return new OrderResource($order);
    }
}
