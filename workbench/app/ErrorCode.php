<?php

declare(strict_types=1);

namespace Workbench\App;

use FusionStack\Laravel\Errors\ErrorCode as Contract;
use FusionStack\Laravel\OpenApi\Description;

/** The playground's own error codes, alongside the package's. */
enum ErrorCode: string implements Contract
{
    #[Description('The order has shipped or was already cancelled, so it cannot be cancelled.')]
    case OrderNotCancellable = 'order_not_cancellable';

    public function status(): int
    {
        return 409;
    }

    public function title(): string
    {
        return 'Order cannot be cancelled';
    }
}
