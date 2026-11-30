<?php

declare(strict_types=1);

namespace Workbench\App\Http\Controllers\Legacy;

use Workbench\App\Models\Order;

/**
 * GET /v1/orders/{order}/invoice as it was before 2026-11-30.atlas, frozen because the new
 * invoice's line items cannot be turned back into the old single amount by a transform.
 */
final class OrderInvoiceController
{
    /**
     * @return array<string, mixed>
     */
    public function __invoke(Order $order): array
    {
        return ['reference' => $order->reference, 'amount_cents' => $order->total_cents, 'served_by' => 'legacy controller'];
    }
}
