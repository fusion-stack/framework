<?php

declare(strict_types=1);

namespace App\Console\Commands;

use Illuminate\Console\Command;
use Illuminate\Filesystem\Filesystem;
use Illuminate\Support\Facades\Process;
use Symfony\Component\Console\Attribute\AsCommand;

use function Laravel\Prompts\confirm;

/**
 * The starter kit's installer: asks which optional parts to include and wires them into the Teams
 * example. It runs once when the project is created, then deletes itself and its stubs.
 *
 * composer create-project runs it as a post-create-project-cmd script. laravel new captures that
 * script's output, so it sets LARAVEL_INSTALLER_DEFER_HOOKS and runs the kit's
 * extra.laravel.installer.post-create-project hook afterwards in the terminal, where it can ask.
 */
#[AsCommand(name: 'starter:install')]
final class StarterInstallCommand extends Command
{
    protected $signature = 'starter:install
        {--mcp : Include the MCP server, so AI clients can use the API}
        {--webhooks : Include webhooks scaffolding}
        {--defaults : Leave out the parts not given as options, without asking}';

    protected $description = 'Choose the starter kit\'s optional parts, then remove this installer';

    /** Endpoint summaries in TeamController, and the MCP tool each becomes. */
    private const array TOOLS = [
        'List teams' => "#[McpTool(name: 'list_teams')]",
        'Get a team' => "#[McpTool(name: 'get_team')]",
        'Create a team' => "#[McpTool(name: 'create_team', destructive: false)]",
        'Update a team' => "#[McpTool(name: 'update_team', destructive: true)]",
        'Delete a team' => "#[McpTool(name: 'delete_team', destructive: true)]",
    ];

    public function handle(Filesystem $files): int
    {
        if (getenv('LARAVEL_INSTALLER_DEFER_HOOKS') !== false) {
            return self::SUCCESS;
        }

        // Symfony Console stays interactive without a terminal, where the prompts would take
        // their defaults without asking, so it needs one too.
        $ask = $this->input->isInteractive() && stream_isatty(STDIN) && ! $this->option('defaults');

        if (! $ask && ! $this->option('defaults') && ! $this->option('mcp') && ! $this->option('webhooks')) {
            $this->components->info('Run php artisan starter:install in a terminal to choose the optional parts, MCP and webhooks, or give them as options: --mcp, --webhooks, or --defaults for neither.');

            return self::SUCCESS;
        }

        $mcp = $this->option('mcp') || ($ask && confirm('Include the MCP server?', default: false, hint: 'AI clients such as Claude can then use the API, with the same keys and scopes.'));
        $webhooks = $this->option('webhooks') || ($ask && confirm('Include webhooks scaffolding?', default: false, hint: 'Creating a team then sends team.created to subscribed endpoints.'));

        if ($mcp && ! $this->installMcp($files)) {
            return self::FAILURE;
        }

        if ($webhooks) {
            $this->installWebhooks($files);
        }

        $this->removeInstaller($files);

        return self::SUCCESS;
    }

    private function installMcp(Filesystem $files): bool
    {
        $result = Process::path(base_path())
            ->forever()
            ->run(['composer', 'require', 'fusion-stack/mcp:^0.1'], function (string $type, string $output): void {
                $this->output->write($output);
            });

        if ($result->failed()) {
            $this->components->error('Could not install fusion-stack/mcp. Fix the error above, then run php artisan starter:install --mcp again.');

            return false;
        }

        $this->editController($files, function (string $code): string {
            $code = str_replace("use FusionStack\\Laravel\\OpenApi\\Endpoint;\n", "use FusionStack\\Laravel\\OpenApi\\Endpoint;\nuse FusionStack\\Mcp\\McpTool;\n", $code);

            foreach (self::TOOLS as $summary => $attribute) {
                $code = preg_replace('/^(\s*)(#\[Endpoint\(\''.preg_quote($summary, '/').'\')/m', "$1{$attribute}\n$1$2", $code, 1) ?? $code;
            }

            return $code;
        }, count(self::TOOLS) + 1, 'McpTool');

        $this->copyStubs($files, 'mcp');
        $this->components->twoColumnDetail('MCP server', '<fg=green>installed</>');
        $this->components->bulletList([
            'The Teams endpoints are MCP tools at /mcp: see php artisan api:mcp:list.',
            'Clients authenticate with an API key, and each call needs the same scopes as the API.',
        ]);

        return true;
    }

    private function installWebhooks(Filesystem $files): void
    {
        $this->editController($files, fn (string $code): string => str_replace(
            [
                "use App\\Models\\Team;\n",
                "        return new TeamResource(Team::query()->create([\n            'name' => \$request->string('data.attributes.name')->toString(),\n            'plan' => \$request->string('data.attributes.plan', 'free')->toString(),\n        ]));\n",
            ],
            [
                "use App\\Models\\Team;\nuse App\\Webhooks\\TeamCreated;\n",
                "        \$team = Team::query()->create([\n            'name' => \$request->string('data.attributes.name')->toString(),\n            'plan' => \$request->string('data.attributes.plan', 'free')->toString(),\n        ]);\n        TeamCreated::dispatch(\$team);\n\n        return new TeamResource(\$team);\n",
            ],
            $code,
        ), 2, 'TeamCreated');

        $this->copyStubs($files, 'webhooks');
        $this->components->twoColumnDetail('Webhooks', '<fg=green>installed</>');
        $this->components->bulletList([
            'Creating a team sends team.created: see app/Webhooks/TeamCreated.php.',
            'Register an endpoint: php artisan api:webhook:create https://example.com/hooks --event="team.*"',
            'Deliveries are queued, so run a worker: php artisan queue:work',
        ]);
    }

    /**
     * Apply an edit to TeamController when it leaves $marker in the code $expected times, and
     * warn otherwise, such as when the controller was changed before the installer ran.
     *
     * @param  callable(string): string  $edit
     */
    private function editController(Filesystem $files, callable $edit, int $expected, string $marker): void
    {
        $path = app_path('Http/Controllers/TeamController.php');

        if (! $files->exists($path)) {
            $this->components->warn('app/Http/Controllers/TeamController.php is gone, so the Teams example was not wired up.');

            return;
        }

        $code = $edit($files->get($path));

        if (substr_count($code, $marker) !== $expected) {
            $this->components->warn('TeamController has changed since the kit was created, so it was not edited. Wire it up by hand.');

            return;
        }

        $files->put($path, $code);
    }

    private function copyStubs(Filesystem $files, string $part): void
    {
        $files->copyDirectory(base_path("stubs/install/{$part}"), base_path());
    }

    /**
     * Kits are copied once, so the installer goes once it has run.
     */
    private function removeInstaller(Filesystem $files): void
    {
        $files->deleteDirectory(base_path('stubs/install'));

        if ($files->isEmptyDirectory(base_path('stubs'))) {
            $files->deleteDirectory(base_path('stubs'));
        }

        $composer = base_path('composer.json');
        $files->put($composer, str_replace([
            ",\n            \"@php artisan starter:install\"",
            ",\n            \"installer\": {\n                \"post-create-project\": [\n                    \"@php artisan starter:install --ansi\"\n                ]\n            }",
        ], '', $files->get($composer)));

        $files->delete(__FILE__);

        foreach ([app_path('Console/Commands'), app_path('Console')] as $directory) {
            if ($files->isEmptyDirectory($directory)) {
                $files->deleteDirectory($directory);
            }
        }

        $this->components->info('The starter kit is ready. This installer has removed itself.');
    }
}
