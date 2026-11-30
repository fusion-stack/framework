<?php

declare(strict_types=1);

namespace Workbench\App\Versioning;

use FusionStack\Laravel\Versioning\VersionChange;

final class AddCustomerOrdersEndpoint extends VersionChange
{
    public string $description = 'Added GET /v1/customers/{customer}/orders';

    public array $addedRoutes = ['customers.orders'];
}
