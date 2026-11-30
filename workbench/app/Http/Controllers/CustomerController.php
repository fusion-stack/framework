<?php

declare(strict_types=1);

namespace Workbench\App\Http\Controllers;

use FusionStack\Laravel\OpenApi\Endpoint;
use FusionStack\Mcp\McpTool;
use Illuminate\Http\Resources\Json\AnonymousResourceCollection;
use Workbench\App\Http\Queries\CustomerQuery;
use Workbench\App\Http\Requests\StoreCustomerRequest;
use Workbench\App\Http\Resources\CustomerResource;
use Workbench\App\Models\Customer;

final class CustomerController
{
    #[Endpoint('List customers')]
    public function index(CustomerQuery $query): AnonymousResourceCollection
    {
        return CustomerResource::collection($query->paginate());
    }

    #[McpTool]
    #[Endpoint('Get a customer')]
    public function show(CustomerQuery $query, string $customer): CustomerResource
    {
        return new CustomerResource($query->find($customer));
    }

    #[Endpoint('Create a customer')]
    public function store(StoreCustomerRequest $request): CustomerResource
    {
        return new CustomerResource(Customer::query()->create([
            'full_name' => $request->string('data.attributes.full_name')->toString(),
            'email' => $request->string('data.attributes.email')->toString(),
        ]));
    }
}
