<?php

declare(strict_types=1);

use App\Http\Controllers\InvoiceEmailController;
use App\Http\Controllers\OrderController;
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

// The root says where things are, for people and tools that open the bare URL. Change or remove it.
Route::get('/', fn () => response()->json([
    'name' => config('app.name'),
    'docs' => Route::has('fusion-stack.docs.reference') ? route('fusion-stack.docs.reference') : null,
    'openapi' => Route::has('fusion-stack.docs.openapi') ? route('fusion-stack.docs.openapi') : null,
], options: JSON_UNESCAPED_SLASHES))->name('home');

Route::prefix('v1')->middleware('fusion-stack')->group(function (): void {
    Route::post('tokens', [TokenController::class, 'store'])->name('tokens.store');

    // PATCH only: updates change just the attributes sent, so PUT would be misleading.
    Route::apiResource('teams', TeamController::class)->except('update');
    Route::patch('teams/{team}', [TeamController::class, 'update'])->name('teams.update');

    Route::apiResource('orders', OrderController::class)->only(['index', 'show', 'store']);

    Route::post('invoice-emails', [InvoiceEmailController::class, 'store'])->name('invoice-emails.store');
    Route::get('orders/{order}/invoice-emails', [InvoiceEmailController::class, 'index'])->name('orders.invoice-emails.index');
});
