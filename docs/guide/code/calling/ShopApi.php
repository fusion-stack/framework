<?php

namespace App\Services;

use Illuminate\Http\Client\PendingRequest;
use Illuminate\Http\Client\RequestException;
use Illuminate\Support\Facades\Http;
use Illuminate\Support\LazyCollection;
use Illuminate\Support\Str;
use Throwable;

final class ShopApi
{
    public function request(): PendingRequest
    {
        return Http::baseUrl(config('services.shop.url'))
            ->withToken(config('services.shop.key'))
            ->withHeaders(['Api-Version' => '2026-11-30.atlas'])
            ->accept('application/vnd.api+json')
            // Rate limited: wait as long as the API says, then try again. Other errors throw at once.
            ->retry(
                3,
                fn (int $attempt, Throwable $e) => (int) $e->response->header('Retry-After') * 1000,
                fn (Throwable $e) => $e instanceof RequestException && $e->response->status() === 429,
            );
    }

    /** Every order, following the next links page by page. */
    public function orders(string $query = ''): LazyCollection
    {
        return LazyCollection::make(function () use ($query) {
            $next = "/v1/orders?page[size]=100{$query}";

            while ($next !== null) {
                $page = $this->request()->get($next)->json();
                yield from $page['data'];
                $next = $page['links']['next'];
            }
        });
    }

    public function createOrder(int $totalCents, string $currency, string $customerId): array
    {
        return $this->request()
            // The same key on every retry of this order, so it is created once.
            ->withHeaders(['Idempotency-Key' => (string) Str::uuid()])
            ->withBody(json_encode(['data' => [
                'type' => 'orders',
                'attributes' => ['total_cents' => $totalCents, 'currency' => $currency],
                'relationships' => ['customer' => ['data' => ['type' => 'customers', 'id' => $customerId]]],
            ]]), 'application/vnd.api+json')
            ->post('/v1/orders')
            ->json('data');
    }
}
