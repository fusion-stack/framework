<?php

declare(strict_types=1);

namespace App\Webhooks;

use App\Http\Resources\TeamResource;
use App\Models\Team;
use FusionStack\Laravel\Webhooks\WebhookEvent;
use Illuminate\Http\Resources\JsonApi\JsonApiResource;

/**
 * Sent to webhook endpoints subscribed to team.created (or team.*) when a team is created.
 * The payload is the team as the API returns it, in each endpoint's pinned version.
 */
final class TeamCreated extends WebhookEvent
{
    public string $type = 'team.created';

    public function __construct(public Team $team) {}

    public function resource(): JsonApiResource
    {
        return new TeamResource($this->team);
    }
}
