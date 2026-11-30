<?php

declare(strict_types=1);

namespace App\Http\Controllers;

use App\Http\Queries\TeamQuery;
use App\Http\Requests\StoreTeamRequest;
use App\Http\Requests\UpdateTeamRequest;
use App\Http\Resources\TeamResource;
use App\Models\Team;
use FusionStack\Laravel\Auth\RequiresScope;
use FusionStack\Laravel\OpenApi\Endpoint;
use Illuminate\Http\Resources\Json\AnonymousResourceCollection;
use Illuminate\Http\Response;

final class TeamController
{
    #[RequiresScope('teams:read', 'Read teams.')]
    #[Endpoint('List teams', 'Teams, newest first. Filter by plan or creation date, and sort by name.')]
    public function index(TeamQuery $query): AnonymousResourceCollection
    {
        return TeamResource::collection($query->paginate());
    }

    #[RequiresScope('teams:read')]
    #[Endpoint('Get a team')]
    public function show(TeamQuery $query, string $team): TeamResource
    {
        return new TeamResource($query->find($team));
    }

    #[RequiresScope('teams:write', 'Create, change and delete teams.')]
    #[Endpoint('Create a team', 'Send an Idempotency-Key header to retry safely.')]
    public function store(StoreTeamRequest $request): TeamResource
    {
        return new TeamResource(Team::query()->create([
            'name' => $request->string('data.attributes.name')->toString(),
            'plan' => $request->string('data.attributes.plan', 'free')->toString(),
        ]));
    }

    #[RequiresScope('teams:write')]
    #[Endpoint('Update a team', 'Changes only the attributes sent.')]
    public function update(UpdateTeamRequest $request, Team $team): TeamResource
    {
        $team->update(array_filter([
            'name' => $request->input('data.attributes.name'),
            'plan' => $request->input('data.attributes.plan'),
        ], fn (mixed $value): bool => $value !== null));

        return new TeamResource($team);
    }

    #[RequiresScope('teams:write')]
    #[Endpoint('Delete a team')]
    public function destroy(Team $team): Response
    {
        $team->delete();

        return response()->noContent();
    }
}
