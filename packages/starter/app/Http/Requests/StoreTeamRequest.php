<?php

declare(strict_types=1);

namespace App\Http\Requests;

use App\Models\Team;
use FusionStack\Laravel\Http\ApiRequest;
use Illuminate\Validation\Rule;

final class StoreTeamRequest extends ApiRequest
{
    /**
     * Descriptions and examples for the API reference.
     *
     * @return array<string, array<string, mixed>|string>
     */
    public function describe(): array
    {
        return [
            'name' => ['description' => "The team's display name.", 'example' => 'Acme Ltd'],
            'plan' => 'The subscription plan. Defaults to free.',
        ];
    }

    /**
     * @return array<string, list<mixed>>
     */
    public function rules(): array
    {
        return [
            'data.type' => ['required', 'in:teams'],
            'data.attributes.name' => ['required', 'string', 'max:255'],
            'data.attributes.plan' => ['sometimes', Rule::in(Team::PLANS)],
        ];
    }
}
