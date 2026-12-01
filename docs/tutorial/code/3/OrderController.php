<?php

declare(strict_types=1);

namespace App\Http\Controllers;

use App\Http\Queries\OrderQuery;
use App\Http\Requests\StoreOrderRequest;
use App\Http\Resources\OrderResource;
use App\Models\Order;
use FusionStack\Laravel\OpenApi\Endpoint;
use Illuminate\Http\Resources\Json\AnonymousResourceCollection;

final class OrderController
{
    #[Endpoint('List orders', 'Orders, newest first.')]
    public function index(OrderQuery $query): AnonymousResourceCollection
    {
        return OrderResource::collection($query->paginate());
    }

    #[Endpoint('Get an order')]
    public function show(OrderQuery $query, string $order): OrderResource
    {
        return new OrderResource($query->find($order));
    }

    #[Endpoint('Place an order', 'New orders are pending until they are paid.')]
    public function store(StoreOrderRequest $request): OrderResource
    {
        return new OrderResource(Order::query()->create([
            'team_id' => $request->integer('data.relationships.team.data.id'),
            'total_cents' => $request->integer('data.attributes.total_cents'),
            'currency' => $request->string('data.attributes.currency')->toString(),
        ]));
    }
}
