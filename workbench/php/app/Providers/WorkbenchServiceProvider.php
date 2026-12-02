<?php

namespace Workbench\App\Providers;

use Illuminate\Http\Middleware\TrustProxies;
use Illuminate\Support\Facades\Route;
use Illuminate\Support\ServiceProvider;
use Workbench\App\ErrorCode;
use Workbench\App\Versioning\AddCustomerOrdersEndpoint;
use Workbench\App\Versioning\FreezeOrderInvoiceForOlderVersions;
use Workbench\App\Versioning\RemoveOrderSummaryEndpoint;
use Workbench\App\Versioning\RenameCustomerNameToFullName;
use Workbench\App\Versioning\RetireOrderReceiptForOlderVersions;

final class WorkbenchServiceProvider extends ServiceProvider
{
    public function boot(): void
    {
        // The orb portal proxies HTTPS, so trust its forwarded headers for correct page links.
        TrustProxies::at('*');

        // Testbench only discovers routes in <root>/workbench/routes, and this playground lives in
        // workbench/php, so load them here with the api group, as Testbench's discovery did.
        Route::middleware('api')->group(dirname(__DIR__, 2).'/routes/api.php');
    }

    public function register(): void
    {
        // Versioning is on in the playground so Api-Version handling can be tried by hand.
        config(['api.versions' => [
            ...config()->array('api.versions'),
            'enabled' => true,
            'latest' => '2026-11-30.atlas',
            'default' => '2026-06-01',
            'changes' => [
                '2026-06-01' => [],
                '2026-11-30.atlas' => [
                    RenameCustomerNameToFullName::class,
                    AddCustomerOrdersEndpoint::class,
                    RemoveOrderSummaryEndpoint::class,
                    RetireOrderReceiptForOlderVersions::class,
                    FreezeOrderInvoiceForOlderVersions::class,
                ],
            ],
            'retired' => ['2025-12-01'],
            // Deprecation headers on every 2026-06-01 response, including requests without a header.
            'deprecated' => ['2026-06-01' => ['sunset' => '2027-06-01']],
            'upgrade_guide_url' => 'https://fusion-stack.dev/upgrading',
            'changelog_url' => 'https://fusion-stack.dev/changelog',
        ]]);

        // A tiny tier so the console can reach a 429 in a few clicks.
        config(['api.rate_limit.tiers.sandbox' => ['limit' => 3, 'per_seconds' => 60]]);
        // The conformance suite sends a few hundred guest requests a minute, so guests get more than
        // the default 60. Rate limiting itself is tried with the sandbox key.
        config(['api.rate_limit.tiers.guest' => ['limit' => 1000, 'per_seconds' => 60]]);
        config(['api.openapi.error_codes' => [ErrorCode::class]]);
        // The seeded webhook endpoints are the playground's own receiver, on 127.0.0.1.
        config(['api.webhooks.allow_private_addresses' => true]);
        // The seeded keys are test keys with fixed values, which work wherever the playground runs.
        config(['api.auth.test_keys_in_production' => true]);

        // laravel/mcp rejects browser requests from origins other than localhost and app.url. The
        // playground is reached through orb portals on their own hostnames, so its request console
        // can call /mcp. Real apps list their own origins in mcp.allowed_origins.
        config(['mcp.allowed_origins' => ['*']]);
    }
}
