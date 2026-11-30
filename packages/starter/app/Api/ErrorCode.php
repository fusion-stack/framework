<?php

declare(strict_types=1);

namespace App\Api;

use FusionStack\Laravel\Errors\ErrorCode as Contract;
use FusionStack\Laravel\OpenApi\Description;

/**
 * This API's own error codes, alongside the package's. Throw them with ApiException, and they
 * are documented in the API reference (config/api.php, `openapi.error_codes`).
 */
enum ErrorCode: string implements Contract
{
    #[Description('The email address or password is wrong.')]
    case InvalidCredentials = 'invalid_credentials';

    public function status(): int
    {
        return match ($this) {
            self::InvalidCredentials => 401,
        };
    }

    public function title(): string
    {
        return match ($this) {
            self::InvalidCredentials => 'Invalid credentials',
        };
    }
}
