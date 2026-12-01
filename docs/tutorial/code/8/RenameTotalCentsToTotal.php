<?php

declare(strict_types=1);

namespace App\Api\Versions;

use FusionStack\Laravel\Versioning\RequestContext;
use FusionStack\Laravel\Versioning\ResponseContext;
use FusionStack\Laravel\Versioning\VersionChange;

final class RenameTotalCentsToTotal extends VersionChange
{
    // What changed, written for API consumers. Feeds the changelog.
    public string $description = 'order.total_cents renamed to order.total, as not every currency has cents.';

    // The resource types or route names this change touches, such as ['customers'].
    public array $resources = ['orders'];

    // Old shape -> new shape: migrate payloads from older clients up to this version.
    public function transformRequest(array $payload, RequestContext $context): array
    {
        return $this->renameAttribute($payload, 'total_cents', 'total');
    }

    // New shape -> old shape: migrate responses down for clients on older versions.
    public function transformResponse(array $document, ResponseContext $context): array
    {
        return $this->renameAttribute($document, 'total', 'total_cents');
    }
}
