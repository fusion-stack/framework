<?php

namespace Workbench\App\Http\Requests;

use FusionStack\Laravel\Http\ApiRequest;
use FusionStack\Laravel\OpenApi\Describe;

#[Describe('statuses', 'Only orders with these statuses, comma-separated, such as `paid,shipped`.')]
#[Describe('min_total_cents', 'Only orders totalling at least this, in cents.')]
final class OrderTotalsRequest extends ApiRequest
{
    /**
     * @return array<string, list<string>>
     */
    public function rules(): array
    {
        return [
            'statuses' => ['sometimes', 'array'],
            'statuses.*' => ['in:pending,paid,shipped,cancelled'],
            'min_total_cents' => ['sometimes', 'integer', 'min:0'],
        ];
    }
}
