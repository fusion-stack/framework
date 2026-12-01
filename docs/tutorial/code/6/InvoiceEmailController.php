<?php

declare(strict_types=1);

namespace App\Http\Controllers;

use App\Api\ErrorCode;
use App\Http\Queries\InvoiceEmailQuery;
use App\Http\Requests\StoreInvoiceEmailRequest;
use App\Http\Resources\InvoiceEmailResource;
use App\Mail\InvoiceMail;
use App\Models\InvoiceEmail;
use App\Models\Order;
use FusionStack\Laravel\Auth\RequiresScope;
use FusionStack\Laravel\Errors\ApiException;
use FusionStack\Laravel\OpenApi\Endpoint;
use Illuminate\Http\Resources\Json\AnonymousResourceCollection;
use Illuminate\Support\Facades\Mail;

final class InvoiceEmailController
{
    #[RequiresScope('orders:read')]
    #[Endpoint("List an order's invoice emails", 'Every time the invoice was sent, newest first.')]
    public function index(InvoiceEmailQuery $query, string $order): AnonymousResourceCollection
    {
        Order::query()->findOrFail($order);

        return InvoiceEmailResource::collection($query->paginate());
    }

    #[RequiresScope('invoices:send', 'Email invoices to customers.')]
    #[Endpoint('Email an invoice', 'Sends the order\'s invoice. Send an Idempotency-Key header, so a retry does not send it twice.')]
    public function store(StoreInvoiceEmailRequest $request): InvoiceEmailResource
    {
        $order = Order::query()->findOrFail($request->integer('data.relationships.order.data.id'));

        if (! in_array($order->status, ['paid', 'shipped'], true)) {
            throw new ApiException(
                ErrorCode::OrderNotPaid,
                "Order {$order->id} is {$order->status}: only paid and shipped orders have an invoice.",
                pointer: '/data/relationships/order/data/id',
            );
        }

        $email = InvoiceEmail::query()->create([
            'order_id' => $order->id,
            'to' => $request->string('data.attributes.to')->toString(),
            'message' => $request->input('data.attributes.message'),
        ]);

        Mail::to($email->to)->send(new InvoiceMail($order, $email->message));
        $email->update(['sent_at' => now()]);

        return new InvoiceEmailResource($email);
    }
}
