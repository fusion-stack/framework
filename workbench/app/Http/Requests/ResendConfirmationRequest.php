<?php

declare(strict_types=1);

namespace Workbench\App\Http\Requests;

use FusionStack\Laravel\Http\ApiRequest;

final class ResendConfirmationRequest extends ApiRequest
{
    /**
     * @return array<string, list<string>>
     */
    public function rules(): array
    {
        return ['email' => ['sometimes', 'email']];
    }
}
