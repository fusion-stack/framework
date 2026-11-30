<?php

declare(strict_types=1);

namespace Workbench\App\Http\Controllers;

use Illuminate\Http\Request;
use Illuminate\Http\Resources\Json\AnonymousResourceCollection;
use Workbench\App\Http\Queries\CustomerQuery;
use Workbench\App\Http\Resources\CustomerResource;
use Workbench\App\Models\Customer;

final class CustomerController
{
    public function index(CustomerQuery $query): AnonymousResourceCollection
    {
        return CustomerResource::collection($query->paginate());
    }

    public function show(CustomerQuery $query, string $customer): CustomerResource
    {
        return new CustomerResource($query->find($customer));
    }

    public function store(Request $request): CustomerResource
    {
        $request->validate([
            'data.type' => ['required', 'in:customers'],
            'data.attributes.full_name' => ['required', 'string', 'max:255'],
            'data.attributes.email' => ['required', 'email', 'unique:customers,email'],
        ]);

        return new CustomerResource(Customer::query()->create([
            'full_name' => $request->string('data.attributes.full_name')->toString(),
            'email' => $request->string('data.attributes.email')->toString(),
        ]));
    }
}
