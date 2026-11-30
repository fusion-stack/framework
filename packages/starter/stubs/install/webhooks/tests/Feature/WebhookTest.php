<?php

declare(strict_types=1);

use FusionStack\Laravel\Webhooks\Signer;
use FusionStack\Laravel\Webhooks\WebhookEndpoint;
use Illuminate\Http\Client\Request;
use Illuminate\Support\Facades\Http;

it('sends team.created to subscribed endpoints, signed with their secret', function (): void {
    Http::fake();
    $endpoint = WebhookEndpoint::register('https://example.test/hooks', ['team.*']);
    WebhookEndpoint::register('https://other.test/hooks', ['invoice.*']);

    $this->api()->withKey(apiKey('teams:write'))
        ->postJson('/v1/teams', ['data' => ['type' => 'teams', 'attributes' => ['name' => 'Acme']]])
        ->assertCreated();

    Http::assertSentCount(1);
    Http::assertSent(function (Request $request) use ($endpoint): bool {
        $event = json_decode($request->body(), true);

        return $request->url() === 'https://example.test/hooks'
            && $event['type'] === 'team.created'
            && $event['data']['attributes']['name'] === 'Acme'
            && Signer::verify($request->body(), $request->header(Signer::HEADER)[0] ?? null, $endpoint->secret);
    });
});
