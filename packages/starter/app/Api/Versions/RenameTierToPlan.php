<?php

declare(strict_types=1);

namespace App\Api\Versions;

use FusionStack\Laravel\Versioning\RequestContext;
use FusionStack\Laravel\Versioning\ResponseContext;
use FusionStack\Laravel\Versioning\VersionChange;

/**
 * An example of a breaking change, for when versioning is on. Your code always implements the
 * latest API, where teams have a `plan`. Suppose older versions called it `tier`: this change
 * translates older clients' requests up to `plan` and the API's responses back down to `tier`.
 *
 * Register a change under the first version it applies to, in config/api.php:
 *
 *     'changes' => ['2027-01-15.atlas' => [RenameTierToPlan::class]],
 *
 * Scaffold your own with php artisan api:version:make.
 */
final class RenameTierToPlan extends VersionChange
{
    public string $description = 'team.tier renamed to team.plan';

    public array $resources = ['teams'];

    public function transformRequest(array $payload, RequestContext $context): array
    {
        return $this->renameAttribute($payload, 'tier', 'plan');
    }

    public function transformResponse(array $document, ResponseContext $context): array
    {
        return $this->renameAttribute($document, 'plan', 'tier');
    }
}
