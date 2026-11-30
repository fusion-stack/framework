<?php

declare(strict_types=1);

namespace Workbench\App\Versioning;

use FusionStack\Laravel\Versioning\VersionChange;

final class RetireOrderReceiptForOlderVersions extends VersionChange
{
    public string $description = 'GET /v1/orders/{order}/receipt is unavailable to versions before 2026-11-30.atlas';

    public array $unavailableToOlderVersions = ['orders.receipt'];
}
