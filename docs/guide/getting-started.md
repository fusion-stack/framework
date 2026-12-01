# Getting started

This guide takes you from nothing to a running API with a resource of your own. It takes about fifteen minutes. Each step shows what you should see, so you can tell it worked before moving on. New terms are explained as they come up, and in the [glossary](../glossary).

## Install the prerequisites

| Tool | Version | Install |
| --- | --- | --- |
| PHP | 8.4 or newer, with `mbstring`, `intl`, `bcmath` and `pdo_sqlite` | [php.net](https://www.php.net/downloads), or [Laravel Herd](https://herd.laravel.com) on macOS and Windows |
| Composer | 2 | [getcomposer.org](https://getcomposer.org/download/) |
| Node | 22 or newer | [nodejs.org](https://nodejs.org) |

The app uses SQLite, so there is no database server to set up. Check your versions:

```sh
php -v && composer -V && node -v
```

## Create an app

```sh
npm create @fusion-stack@latest my-api -- --api --yes
```

This creates an API-only app in `my-api` with the defaults: no MCP server and no webhooks. Leave out `--api --yes` to be asked instead, including whether you want a Nuxt frontend. The [starter kit guide](./starter-kit) explains each choice. It ends with:

```text
└  Your Fusion Stack app is ready. Commit everything: from here on it is your code.
```

::: details It says php or composer was not found
Install the missing tool from the table above, open a new terminal so it is on your `PATH`, then run the command again in an empty directory.
:::

## Run it

```sh
cd my-api
php artisan serve
```

Open `http://localhost:8000`. The root says where things are:

```json
{ "name": "My API", "docs": "http://localhost:8000/docs", "openapi": "http://localhost:8000/docs/openapi.json" }
```

`http://localhost:8000/docs` is the API reference, generated from your code. Keep the server running, and use a second terminal for the next steps.

## Make your first request

The app comes with one example resource, **teams**. Ask for them without credentials:

```sh
curl localhost:8000/v1/teams
```

```json
{ "errors": [{ "status": "401", "code": "unauthenticated", "title": "Unauthorized",
  "detail": "Authenticate to use this endpoint.", "meta": { "request_id": "req_01m8rbskxwq3nwtpjz3qpg1cck" } }] }
```

Every error looks like this: a stable `code` your clients can check, and a `request_id` that matches the logs. Create an **API key** with the **scopes** it needs. A scope is a permission, such as reading teams:

```sh
php artisan api:key:create "Local" --scope=teams:read --scope=teams:write --scope=projects:read --scope=projects:write
```

```text
   INFO  Created API key 1. Copy it now: it is not stored and cannot be shown again.

  fs_live_…
```

Keep the key in a variable, then try again:

```sh
export KEY=fs_live_…
curl localhost:8000/v1/teams -H "Authorization: Bearer $KEY"
```

```json
{
  "data": [
    {
      "id": "12",
      "type": "teams",
      "attributes": { "name": "Ferry-Adams", "plan": "enterprise", "created_at": "2026-12-01T08:33:15.000000Z", "updated_at": "2026-12-01T08:33:15.000000Z" }
    }
  ],
  "links": { "first": "http://localhost:8000/v1/teams?page%5Bsize%5D=25", "prev": null, "next": null },
  "meta": { "page": { "size": 25 } }
}
```

This is [JSON:API](../concepts/json-api): every resource has an `id`, a `type` and its `attributes`, and lists are paginated.

## Add a resource

Now add **projects**, which belong to a team. Create the model, its migration and a factory:

```sh
php artisan make:model Project -mf
```

### The table and the model

::: code-group

```php [database/migrations/2026_12_01_083339_create_projects_table.php]
<?php

declare(strict_types=1);

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    public function up(): void
    {
        Schema::create('projects', function (Blueprint $table): void {
            $table->id();
            $table->foreignId('team_id')->constrained()->cascadeOnDelete();
            $table->string('name');
            $table->string('status')->default('active');
            $table->timestamps();
        });
    }

    public function down(): void
    {
        Schema::dropIfExists('projects');
    }
};
```

:::

::: code-group

```php [app/Models/Project.php]
<?php

declare(strict_types=1);

namespace App\Models;

use Database\Factories\ProjectFactory;
use Illuminate\Database\Eloquent\Attributes\Fillable;
use Illuminate\Database\Eloquent\Factories\HasFactory;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Database\Eloquent\Relations\BelongsTo;

/**
 * @property int $id
 * @property string $name
 * @property string $status
 */
#[Fillable(['team_id', 'name', 'status'])]
final class Project extends Model
{
    /** @use HasFactory<ProjectFactory> */
    use HasFactory;

    public const array STATUSES = ['active', 'archived'];

    /** @return BelongsTo<Team, $this> */
    public function team(): BelongsTo
    {
        return $this->belongsTo(Team::class);
    }
}
```

:::

::: code-group

```php [database/factories/ProjectFactory.php]
<?php

declare(strict_types=1);

namespace Database\Factories;

use App\Models\Project;
use App\Models\Team;
use Illuminate\Database\Eloquent\Factories\Factory;

/** @extends Factory<Project> */
final class ProjectFactory extends Factory
{
    public function definition(): array
    {
        return [
            'team_id' => Team::factory(),
            'name' => fake()->words(2, true),
            'status' => fake()->randomElement(Project::STATUSES),
        ];
    }
}
```

:::

```sh
php artisan migrate
```

### What clients see

The **resource** says which attributes and relationships a project shows. `#[Describe]` documents them in the API reference.

::: code-group

```php [app/Http/Resources/ProjectResource.php]
<?php

declare(strict_types=1);

namespace App\Http\Resources;

use FusionStack\Laravel\OpenApi\Describe;
use Illuminate\Http\Resources\JsonApi\JsonApiResource;

#[Describe('name', "The project's name.")]
#[Describe('status', 'Whether the project is in use.', values: [
    'active' => 'In use',
    'archived' => 'Kept for reference, read only',
])]
#[Describe('created_at', 'When the project was created.')]
#[Describe('team', 'The team that owns the project.')]
final class ProjectResource extends JsonApiResource
{
    /** @var list<string> */
    public array $attributes = ['name', 'status', 'created_at'];

    /** @var list<string> */
    public array $relationships = ['team'];
}
```

:::

### What clients may ask for

The **query** lists what a client may include, filter and sort by. Anything else is rejected with a `400`, so no one can run a query you did not plan for.

::: code-group

```php [app/Http/Queries/ProjectQuery.php]
<?php

declare(strict_types=1);

namespace App\Http\Queries;

use App\Models\Project;
use FusionStack\Laravel\OpenApi\Describe;
use FusionStack\Laravel\Query\ApiQuery;

/** @extends ApiQuery<Project> */
#[Describe('status', 'active or archived.')]
final class ProjectQuery extends ApiQuery
{
    protected string $model = Project::class;

    protected array $includes = ['team'];

    protected array $fields = [
        'projects' => ['name', 'status', 'created_at', 'team'],
        'teams' => ['name', 'plan', 'created_at', 'updated_at'],
    ];

    protected array $filters = [
        'status' => ['eq', 'in'],
    ];

    protected array $sorts = ['name', 'created_at'];

    protected string $defaultSort = '-created_at';
}
```

:::

### What clients may send

The **form request** validates new projects. Its rules also become the request body schema in the API reference.

::: code-group

```php [app/Http/Requests/StoreProjectRequest.php]
<?php

declare(strict_types=1);

namespace App\Http\Requests;

use App\Models\Project;
use FusionStack\Laravel\Http\ApiRequest;
use Illuminate\Validation\Rule;

final class StoreProjectRequest extends ApiRequest
{
    /** @return array<string, array<string, mixed>|string> */
    public function describe(): array
    {
        return [
            'name' => ['description' => "The project's name.", 'example' => 'Website relaunch'],
            'status' => 'active or archived. Defaults to active.',
            'team' => 'The team that owns the project.',
        ];
    }

    /** @return array<string, list<mixed>> */
    public function rules(): array
    {
        return [
            'data.type' => ['required', 'in:projects'],
            'data.attributes.name' => ['required', 'string', 'max:255'],
            'data.attributes.status' => ['sometimes', Rule::in(Project::STATUSES)],
            'data.relationships.team.data.id' => ['required', 'exists:teams,id'],
        ];
    }
}
```

:::

### The endpoints

Each action says which scope it needs with `#[RequiresScope]`, and describes itself with `#[Endpoint]`:

::: code-group

```php [app/Http/Controllers/ProjectController.php]
<?php

declare(strict_types=1);

namespace App\Http\Controllers;

use App\Http\Queries\ProjectQuery;
use App\Http\Requests\StoreProjectRequest;
use App\Http\Resources\ProjectResource;
use App\Models\Project;
use FusionStack\Laravel\Auth\RequiresScope;
use FusionStack\Laravel\OpenApi\Endpoint;
use Illuminate\Http\Resources\Json\AnonymousResourceCollection;

final class ProjectController
{
    #[RequiresScope('projects:read', 'Read projects.')]
    #[Endpoint('List projects', 'Projects, newest first. Filter by status, and include each team.')]
    public function index(ProjectQuery $query): AnonymousResourceCollection
    {
        return ProjectResource::collection($query->paginate());
    }

    #[RequiresScope('projects:read')]
    #[Endpoint('Get a project')]
    public function show(ProjectQuery $query, string $project): ProjectResource
    {
        return new ProjectResource($query->find($project));
    }

    #[RequiresScope('projects:write', 'Create projects.')]
    #[Endpoint('Create a project', 'Send an Idempotency-Key header to retry safely.')]
    public function store(StoreProjectRequest $request): ProjectResource
    {
        return new ProjectResource(Project::query()->create([
            'team_id' => $request->integer('data.relationships.team.data.id'),
            'name' => $request->string('data.attributes.name')->toString(),
            'status' => $request->string('data.attributes.status', 'active')->toString(),
        ]));
    }
}
```

:::

Add the routes inside the `v1` group in `routes/api.php`, after the teams routes. Routes in that group get API keys and scopes, rate limits, idempotency, HTTP caching and JSON:API errors:

::: code-group

```php [routes/api.php]
use App\Http\Controllers\ProjectController;

Route::prefix('v1')->middleware('fusion-stack')->group(function (): void {
    // ... the tokens and teams routes

    Route::apiResource('projects', ProjectController::class)->only(['index', 'show', 'store']);
});
```

:::

## Try it

Create a project for team 1. The `Idempotency-Key` header makes the request safe to retry: sending it again returns the same project instead of creating another. See [idempotency](../concepts/idempotency).

```sh
curl -X POST localhost:8000/v1/projects -H "Authorization: Bearer $KEY" \
  -H "Idempotency-Key: first-project" -H "Content-Type: application/vnd.api+json" \
  -d '{"data":{"type":"projects","attributes":{"name":"Website relaunch"},"relationships":{"team":{"data":{"type":"teams","id":"1"}}}}}'
```

```json
{ "data": { "id": "1", "type": "projects", "attributes": { "name": "Website relaunch", "status": "active", "created_at": "2026-12-01T08:34:09.000000Z" } } }
```

List projects with their team, asking only for the team's name:

```sh
curl -g "localhost:8000/v1/projects?include=team&fields[teams]=name" -H "Authorization: Bearer $KEY"
```

```json
{
  "data": [
    {
      "id": "1",
      "type": "projects",
      "attributes": { "name": "Website relaunch", "status": "active", "created_at": "2026-12-01T08:34:09.000000Z" },
      "relationships": { "team": { "data": { "id": "1", "type": "teams" } } }
    }
  ],
  "links": { "first": "…", "prev": null, "next": null },
  "meta": { "page": { "size": 25 } },
  "included": [{ "id": "1", "type": "teams", "attributes": { "name": "Goyette-Wintheiser" } }]
}
```

Ask for something the query does not allow, or send an invalid project, and the error says what is wrong:

```sh
curl -g "localhost:8000/v1/projects?sort=status" -H "Authorization: Bearer $KEY"
```

```json
{ "errors": [{ "status": "400", "code": "invalid_sort", "title": "Invalid sort",
  "detail": "Results cannot be sorted by [status]. Available: name, created_at.",
  "source": { "parameter": "sort" }, "meta": { "request_id": "req_01m8rbtt8xdkqabxgfnzj47yxz" } }] }
```

Reload `http://localhost:8000/docs`: the projects endpoints are there, with your descriptions.

::: details curl fails on a URL with [ in it
curl reads `[` in a URL as a pattern. Pass `-g`, as above, or quote the URL and escape the brackets as `%5B` and `%5D`.
:::

::: details The request gets a 403 insufficient_scope
The key does not have the scope the endpoint needs. Create a key with `--scope=projects:read --scope=projects:write`, as above, and use that one.
:::

## Test it

The kit uses [Pest](https://pestphp.com) with Fusion Stack's testing helpers. `apiKey()` creates a key with the given scopes.

::: code-group

```php [tests/Feature/ProjectTest.php]
<?php

declare(strict_types=1);

use App\Models\Project;
use App\Models\Team;

it('lists projects with their team', function (): void {
    Project::factory()->for(Team::factory()->create(['name' => 'Acme']))->create(['name' => 'Website relaunch']);

    $this->api()->withKey(apiKey('projects:read'))->getJson('/v1/projects?include=team')
        ->assertJsonApiCollection('projects', 1)
        ->assertJsonPath('data.0.attributes.name', 'Website relaunch')
        ->assertJsonPath('included.0.attributes.name', 'Acme');
});

it('creates a project for a team', function (): void {
    $team = Team::factory()->create();

    $this->api()->withKey(apiKey('projects:write'))->postJson('/v1/projects', ['data' => [
        'type' => 'projects',
        'attributes' => ['name' => 'Website relaunch'],
        'relationships' => ['team' => ['data' => ['type' => 'teams', 'id' => (string) $team->id]]],
    ]])->assertCreated()->assertJsonApiResource('projects')->assertJsonPath('data.attributes.status', 'active');
});

it('needs the projects:write scope to create one', function (): void {
    $this->api()->withKey(apiKey('projects:read'))->postJson('/v1/projects', ['data' => ['type' => 'projects']])
        ->assertApiError('insufficient_scope', 403);
});
```

:::

```sh
composer check   # Pint, PHPStan and Pest
composer api     # checks every endpoint is described, then writes openapi.json
```

```text
  Tests:    18 passed (110 assertions)
```

`openapi.json` is the API's contract, generated from the code. Commit it with your change, so a pull request shows exactly what changed for clients. CI checks it is up to date.

## Next steps

- [Core concepts](../concepts/versioning): versioning, JSON:API, caching and idempotency.
- [Starter kit](./starter-kit): everything else in the app, authentication and Octane.
- [Client project setup](./client-setup): generate a typed TypeScript client for a frontend.
- [MCP server](./mcp): let AI clients such as Claude use the API.
