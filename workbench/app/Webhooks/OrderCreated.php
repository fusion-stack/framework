<?php

declare(strict_types=1);

namespace Workbench\App\Webhooks;

use FusionStack\Laravel\Webhooks\WebhookEvent;
use Illuminate\Http\Resources\JsonApi\JsonApiResource;
use Workbench\App\Http\Resources\OrderResource;
use Workbench\App\Models\Order;

/** Sent when an order is placed. */
final class OrderCreated extends WebhookEvent
{
    public string $type = 'order.created';

    public array $include = ['customer'];

    public function __construct(public Order $order) {}

    public function resource(): JsonApiResource
    {
        return new OrderResource($this->order);
    }
}
