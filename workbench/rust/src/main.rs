//! The Laravel for Rust playground: the same `/v1` example API as the PHP playground in
//! `workbench/php`, built with fusion-stack-laravel-rust, so `spec/conformance` runs against both.

mod data;
mod versioning;

use std::process::ExitCode;
use std::sync::Arc;

use fusion_stack::errors::{ApiError, CONTENT_TYPE};
use fusion_stack::versioning::{Deprecated, Versions};
use fusion_stack::{Config, FusionStack};
use laravel::prelude::*;
use laravel::validation::InvalidInput;
use serde_json::{Value, json};

fn json_api(document: Value) -> Response {
    Response::new(Json(document)).with_header("content-type", CONTENT_TYPE)
}

fn order_id(request: &Request, name: &str) -> laravel::Result<&'static data::Order> {
    let id = request
        .current_route()
        .and_then(|route| route.param(name))
        .and_then(|id| id.parse::<u64>().ok());
    id.and_then(data::order)
        .ok_or_else(|| ApiError::not_found().into_error())
}

async fn orders_index() -> Response {
    json_api(json!({ "data": data::ORDERS.iter().map(data::Order::resource).collect::<Vec<_>>() }))
}

async fn orders_show(request: Request) -> laravel::Result<Response> {
    Ok(json_api(
        json!({ "data": order_id(&request, "order")?.resource() }),
    ))
}

async fn customers_show(request: Request) -> laravel::Result<Response> {
    let id = request
        .current_route()
        .and_then(|route| route.param("customer"))
        .and_then(|id| id.parse::<u64>().ok());
    let customer = id
        .and_then(data::customer)
        .ok_or_else(|| ApiError::not_found().into_error())?;
    Ok(json_api(json!({ "data": customer.resource() })))
}

async fn customer_orders(request: Request) -> laravel::Result<Response> {
    let id = request
        .current_route()
        .and_then(|route| route.param("customer"))
        .and_then(|id| id.parse::<u64>().ok());
    let customer = id
        .and_then(data::customer)
        .ok_or_else(|| ApiError::not_found().into_error())?;
    let orders: Vec<Value> = data::ORDERS
        .iter()
        .filter(|order| order.customer_id == customer.id)
        .map(data::Order::resource)
        .collect();
    Ok(json_api(json!({ "data": orders })))
}

#[laravel::input]
struct ResendConfirmation {
    email: Option<String>,
}

/// A plain action endpoint: validates its input and accepts the work.
async fn resend_confirmation(request: Request) -> laravel::Result<Response> {
    let order = order_id(&request, "order")?;
    let location = format!("{}/v1/orders/{}", request.origin(), order.id);
    let input: ResendConfirmation = request.parse()?;
    let email = input
        .email
        .unwrap_or_else(|| "customer@example.test".to_owned());
    let valid = email
        .split_once('@')
        .is_some_and(|(user, domain)| !user.is_empty() && domain.contains('.'));
    if !valid {
        return Err(InvalidInput::new()
            .with("email", "The email field must be a valid email address.")
            .into());
    }
    Ok(
        Response::new(Json(json!({ "status": "queued", "to": email })))
            .with_status(202)
            .with_header("location", location),
    )
}

async fn order_summary(request: Request) -> laravel::Result<Json<Value>> {
    let order = order_id(&request, "order")?;
    Ok(Json(
        json!({ "reference": order.reference, "total_cents": order.total_cents }),
    ))
}

async fn order_receipt(request: Request) -> laravel::Result<Json<Value>> {
    let order = order_id(&request, "order")?;
    Ok(Json(json!({
        "reference": order.reference,
        "lines": [{ "description": "Order total", "amount_cents": order.total_cents }],
    })))
}

async fn order_invoice(request: Request) -> laravel::Result<Json<Value>> {
    let order = order_id(&request, "order")?;
    let net = order.total_cents * 5 / 6;
    Ok(Json(json!({
        "reference": order.reference,
        "lines": [{ "description": "Order total", "net_cents": net, "tax_cents": order.total_cents - net }],
        "served_by": "current route",
    })))
}

/// GET /v1/orders/{order}/invoice as it was before 2026-11-30.atlas, frozen because the new
/// invoice's line items cannot be turned back into the old single amount by a transform.
pub async fn legacy_order_invoice(request: Request) -> laravel::Result<Response> {
    let order = order_id(&request, "order")?;
    Ok(Response::new(Json(json!({
        "reference": order.reference,
        "amount_cents": order.total_cents,
        "served_by": "legacy controller",
    }))))
}

fn fusion_stack() -> FusionStack {
    // Versioning is on in the playground so Api-Version handling can be tried by hand.
    FusionStack::new(
        Config::new().versions(
            Versions::new("2026-11-30.atlas")
                .default_version("2026-06-01")
                .version("2026-06-01", vec![])
                .version(
                    "2026-11-30.atlas",
                    vec![
                        Arc::new(versioning::RenameCustomerNameToFullName),
                        Arc::new(versioning::AddCustomerOrdersEndpoint),
                        Arc::new(versioning::RemoveOrderSummaryEndpoint),
                        Arc::new(versioning::RetireOrderReceiptForOlderVersions),
                        Arc::new(versioning::FreezeOrderInvoiceForOlderVersions),
                    ],
                )
                .retired("2025-12-01")
                // Deprecation headers on every 2026-06-01 response, including requests without a header.
                .deprecated("2026-06-01", Deprecated::new().sunset("2027-06-01"))
                .upgrade_guide_url("https://fusion-stack.dev/upgrading")
                .changelog_url("https://fusion-stack.dev/changelog"),
        ),
    )
}

fn main() -> ExitCode {
    let api = fusion_stack();
    let provider = api.clone();

    Application::configure()
        // Reached as localhost in CI and through portal hosts in orbs, so no host is singled out.
        .with_middleware(|middleware, _| {
            middleware.trust_hosts(["*"]);
        })
        .with_providers(move |providers| {
            providers.add(provider);
        })
        .with_routing(move |routing, _| {
            routing.health("/up");
            // The PHP playground serves its API at /v1, not /api/v1.
            routing.api_prefix("");
            routing.web(|route| {
                route.get("/", async || {
                    Response::new(laravel::axum::response::Html(include_str!(
                        "../../php/resources/console.html"
                    )))
                });
            });
            routing.api(move |route| {
                route.prefix("/v1").middleware(api).group(|route| {
                    route.get("/customers/{customer}", customers_show);
                    route.get("/customers/{customer}/orders", customer_orders);
                    route.get("/orders", orders_index);
                    route.get("/orders/{order}", orders_show);
                    route.post("/orders/{order}/resend-confirmation", resend_confirmation);
                    route.get("/orders/{order}/summary", order_summary);
                    route.get("/orders/{order}/receipt", order_receipt);
                    route.get("/orders/{order}/invoice", order_invoice);
                });
            });
        })
        .run()
}
