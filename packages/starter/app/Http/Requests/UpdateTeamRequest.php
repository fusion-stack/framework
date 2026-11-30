<?php

declare(strict_types=1);

namespace App\Http\Requests;

use App\Models\Team;
use FusionStack\Laravel\Http\ApiRequest;
use Illuminate\Validation\Rule;

final class UpdateTeamRequest extends ApiRequest
{
    /**
     * @return array<string, array<string, mixed>|string>
     */
    public function describe(): array
    {
        return [
            'name' => "The team's display name.",
            'plan' => 'The subscription plan.',
        ];
    }

    /**
     * Only the attributes sent are changed.
     *
     * @return array<string, list<mixed>>
     */
    public function rules(): array
    {
        return [
            'data.type' => ['required', 'in:teams'],
            'data.attributes.name' => ['sometimes', 'string', 'max:255'],
            'data.attributes.plan' => ['sometimes', Rule::in(Team::PLANS)],
        ];
    }
}
