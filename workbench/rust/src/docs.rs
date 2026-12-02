//! What the OpenAPI document says about each endpoint, as the PHP playground's #[Endpoint],
//! #[Describe] and #[RequiresScope] attributes say it.

use fusion_stack::Config;
use fusion_stack::openapi::Endpoint;
use serde_json::json;

use crate::api;

pub fn describe(config: Config) -> Config {
    config
        .openapi_info("Fusion Stack Playground", None)
        .error_codes([std::sync::Arc::new(api::OrderNotCancellable) as _])
        .endpoint("GET /v1/cache-key", Endpoint::unnamed())
        .endpoint(
            "POST /v1/whoami",
            Endpoint::new("Who am I").description("The client the request is authenticated as."),
        )
        .endpoint(
            "GET /v1/customers",
            Endpoint::new("List customers").query(&api::customers()).collection(),
        )
        .endpoint(
            "POST /v1/customers",
            Endpoint::new("Create a customer").resource("customers").json_api_body(
                json!({ "type": "object", "properties": { "data": { "type": "object", "properties": {
                    "type": { "enum": ["customers"] },
                    "attributes": { "type": "object", "properties": {
                        "full_name": { "maxLength": 255, "type": "string" },
                        "email": { "format": "email", "type": "string" },
                    }, "required": ["full_name", "email"] },
                }, "required": ["type", "attributes"] } }, "required": ["data"] }),
                json!({ "data": { "type": "customers", "attributes": { "full_name": "Delores Crooks", "email": "delores@example.org" } } }),
            ),
        )
        .endpoint(
            "GET /v1/customers/{customer}",
            Endpoint::new("Get a customer").query(&api::customers()),
        )
        .endpoint(
            "GET /v1/customers/{customer}/orders",
            Endpoint::unnamed().operation_id("customers.orders"),
        )
        .endpoint(
            "GET /v1/order-statuses",
            Endpoint::new("Order statuses")
                .description("Every status an order can have, in fulfilment order, and what it means.")
                .operation_id("order-statuses"),
        )
        .endpoint(
            "GET /v1/orders",
            Endpoint::new("List orders")
                .description("Orders, newest first. Filter by status, total or reference, and include each customer.")
                .query(&api::orders())
                .collection(),
        )
        .endpoint(
            "POST /v1/orders",
            Endpoint::new("Create an order")
                .description("Creates a pending order for a customer.")
                .resource("orders")
                .json_api_body(
                    json!({ "type": "object", "properties": { "data": { "type": "object", "properties": {
                        "type": { "enum": ["orders"] },
                        "attributes": { "type": "object", "properties": {
                            "total_cents": { "minimum": 0, "type": "integer", "description": "The order total in the smallest unit of the currency.", "examples": [4999] },
                            "currency": { "minLength": 3, "maxLength": 3, "type": "string", "description": "An ISO 4217 currency code.", "examples": ["GBP"] },
                        }, "required": ["total_cents", "currency"] },
                        "relationships": { "type": "object", "properties": {
                            "customer": { "type": "object", "properties": { "data": { "type": "object", "properties": { "id": {} }, "required": ["id"] } }, "required": ["data"], "description": "The customer placing the order." },
                        }, "required": ["customer"] },
                    }, "required": ["type", "attributes", "relationships"] } }, "required": ["data"] }),
                    json!({ "data": { "type": "orders", "attributes": { "total_cents": 4999, "currency": "GBP" }, "relationships": { "customer": { "data": { "id": "1" } } } } }),
                ),
        )
        .endpoint(
            "GET /v1/orders/{order}",
            Endpoint::new("Get an order").query(&api::orders()),
        )
        .endpoint(
            "POST /v1/orders/{order}/cancel",
            Endpoint::new("Cancel an order")
                .description("Only pending and paid orders can be cancelled; others get a 409 order_not_cancellable.")
                .resource("orders")
                .scope("orders:write", "Change orders, such as cancelling them."),
        )
        .endpoint(
            "POST /v1/orders/{order}/resend-confirmation",
            Endpoint::new("Resend the confirmation email")
                .operation_id("orders.resend-confirmation")
                .body(
                    json!({ "type": "object", "properties": { "email": { "format": "email", "type": "string" } } }),
                    json!({ "email": "user@example.com" }),
                ),
        )
        .endpoint("GET /v1/orders/{order}/summary", Endpoint::unnamed().operation_id("orders.summary"))
        .endpoint("GET /v1/orders/{order}/receipt", Endpoint::unnamed().operation_id("orders.receipt"))
        .endpoint("GET /v1/orders/{order}/invoice", Endpoint::unnamed().operation_id("orders.invoice"))
}
