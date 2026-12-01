<?php

declare(strict_types=1);

// The API reference is generated from the code: these keep it complete and served.

it('describes everything in the API reference', function (): void {
    $this->artisan('api:docs:lint', ['--fail' => true])->assertSuccessful();
});

it('serves the OpenAPI document and the reference', function (): void {
    $this->getJson('/docs/openapi.json')->assertOk()->assertJsonPath('paths./v1/teams.get.summary', 'List teams');
    $this->get('/docs')->assertOk();
});

it('links to the reference from the root', function (): void {
    $this->getJson('/')->assertOk()->assertExactJson([
        'name' => config('app.name'),
        'docs' => url('/docs'),
        'openapi' => url('/docs/openapi.json'),
    ]);
});
