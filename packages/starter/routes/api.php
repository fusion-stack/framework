<?php

declare(strict_types=1);

use App\Http\Controllers\TeamController;
use App\Http\Controllers\TokenController;
use Illuminate\Support\Facades\Route;

/*
|--------------------------------------------------------------------------
| API routes
|--------------------------------------------------------------------------
|
| Routes in the fusion-stack middleware group get request IDs, API keys and
| scopes, rate limits, idempotency, HTTP caching, versioning and JSON:API
| errors, and appear in the OpenAPI document and the reference at /docs.
|
*/

Route::prefix('v1')->middleware('fusion-stack')->group(function (): void {
    Route::post('tokens', [TokenController::class, 'store'])->name('tokens.store');

    // PATCH only: updates change just the attributes sent, so PUT would be misleading.
    Route::apiResource('teams', TeamController::class)->except('update');
    Route::patch('teams/{team}', [TeamController::class, 'update'])->name('teams.update');
});
