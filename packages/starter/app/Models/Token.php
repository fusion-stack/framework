<?php

declare(strict_types=1);

namespace App\Models;

use Laravel\Sanctum\PersonalAccessToken;

/**
 * Sanctum's token, as this app's own model so the API reference can type TokenResource from it.
 * Registered in AppServiceProvider.
 */
final class Token extends PersonalAccessToken
{
    protected $table = 'personal_access_tokens';
}
