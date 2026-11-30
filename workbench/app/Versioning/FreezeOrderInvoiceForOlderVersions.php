<?php

declare(strict_types=1);

namespace Workbench\App\Versioning;

use FusionStack\Laravel\Versioning\VersionChange;
use Workbench\App\Http\Controllers\Legacy\OrderInvoiceController;

final class FreezeOrderInvoiceForOlderVersions extends VersionChange
{
    public string $description = 'GET /v1/orders/{order}/invoice returns line items with tax instead of one amount';

    public array $legacyControllers = ['orders.invoice' => OrderInvoiceController::class];
}
