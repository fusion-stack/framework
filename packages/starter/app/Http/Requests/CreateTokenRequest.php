<?php

declare(strict_types=1);

namespace App\Http\Requests;

use FusionStack\Laravel\Http\ApiRequest;

final class CreateTokenRequest extends ApiRequest
{
    /**
     * @return array<string, array<string, mixed>|string>
     */
    public function describe(): array
    {
        return [
            'email' => ['description' => "The user's email address.", 'example' => 'test@example.com'],
            'password' => ['description' => "The user's password.", 'example' => 'password'],
            'name' => ['description' => 'What the token is for, such as the device it is used on.', 'example' => 'iPhone'],
            'scopes' => ['description' => 'The scopes to grant, such as teams:read. Defaults to every scope.', 'example' => ['teams:read']],
        ];
    }

    /**
     * @return array<string, list<string>>
     */
    public function rules(): array
    {
        return [
            'data.type' => ['required', 'in:tokens'],
            'data.attributes.email' => ['required', 'email'],
            'data.attributes.password' => ['required', 'string'],
            'data.attributes.name' => ['required', 'string', 'max:255'],
            'data.attributes.scopes' => ['sometimes', 'array'],
            'data.attributes.scopes.*' => ['string'],
        ];
    }
}
