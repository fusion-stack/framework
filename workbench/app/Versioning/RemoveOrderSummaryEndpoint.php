<?php

declare(strict_types=1);

namespace Workbench\App\Versioning;

use FusionStack\Laravel\Versioning\VersionChange;

final class RemoveOrderSummaryEndpoint extends VersionChange
{
    public string $description = 'Removed GET /v1/orders/{order}/summary; use GET /v1/orders/{order}';

    public array $removedRoutes = ['orders.summary'];
}
