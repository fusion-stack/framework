<?php

declare(strict_types=1);

use App\Models\Team;
use FusionStack\Mcp\Testing\InteractsWithMcp;

uses(InteractsWithMcp::class);

it('lists teams for AI clients', function (): void {
    Team::factory()->createMany([['name' => 'Beta'], ['name' => 'Alpha']]);

    $this->callMcpTool('list_teams', ['sort' => ['name']], token: apiKey('teams:read'))
        ->assertOk()
        ->assertStructuredContentPath('data.0.name', 'Alpha');
});

it('needs the same scopes as the API', function (): void {
    $team = Team::factory()->create();

    $this->callMcpTool('delete_team', ['team' => $team->id], token: apiKey('teams:read'))
        ->assertHasErrors(['insufficient_scope']);

    expect(Team::query()->count())->toBe(1);
});

it('marks the tools that change data, so clients can ask first', function (): void {
    $this->artisan('api:mcp:list')->expectsTable(['Tool', 'Endpoint', 'Safety', 'Scopes'], [
        ['create_team', 'POST /v1/teams', 'additive', 'teams:write'],
        ['delete_team', 'DELETE /v1/teams/{team}', 'destructive', 'teams:write'],
        ['get_team', 'GET /v1/teams/{team}', 'read-only', 'teams:read'],
        ['list_teams', 'GET /v1/teams', 'read-only', 'teams:read'],
        ['update_team', 'PATCH /v1/teams/{team}', 'destructive', 'teams:write'],
    ]);
});
