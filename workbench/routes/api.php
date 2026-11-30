<?php

declare(strict_types=1);

use Illuminate\Support\Facades\Route;
use Workbench\App\Http\Controllers\CustomerController;
use Workbench\App\Http\Controllers\OrderController;

/*
|--------------------------------------------------------------------------
| Playground API
|--------------------------------------------------------------------------
|
| A small example API built with fusion-stack/laravel, for trying package
| features by hand. Add routes here as features land. Routes are mounted
| under /v1, as the spec recommends for real projects.
|
*/

// Request console for sending requests to this API from a browser.
Route::get('/', fn () => response()->file(dirname(__DIR__).'/resources/console.html'));

Route::prefix('v1')->middleware('fusion-stack')->group(function (): void {
    Route::get('customers', [CustomerController::class, 'index']);
    Route::post('customers', [CustomerController::class, 'store']);
    Route::get('customers/{customer}', [CustomerController::class, 'show']);

    Route::get('orders', [OrderController::class, 'index']);
    Route::post('orders', [OrderController::class, 'store']);
    Route::get('orders/{order}', [OrderController::class, 'show']);
    Route::post('orders/{order}/cancel', [OrderController::class, 'cancel']);
});
