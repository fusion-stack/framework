//! The Laravel for Rust playground: the same `/v1` example API as the PHP playground in
//! `workbench/php`, built with fusion-stack-laravel-rust, so `spec/conformance` runs against both.

mod api;
mod docs;
mod seeders;
#[cfg(test)]
mod tests;
mod versioning;

use std::process::ExitCode;
use std::sync::Arc;

use fusion_stack::rate_limit::Tier;
use fusion_stack::resources::{Kind, Resource};
use fusion_stack::versioning::{Deprecated, Versions};
use fusion_stack::{CacheControl, CacheResponse, Config, FusionStack, RequiresScope};
use laravel::prelude::*;

fn resources() -> [Resource; 2] {
    [
        Resource::new("customers", "customers")
            .attribute("full_name", Kind::String)
            .attribute("email", Kind::String)
            .attribute("created_at", Kind::Timestamp)
            .nullable()
            .has_many("orders", "orders", "customer_id")
            .describe("full_name", "The customer's name as they gave it.")
            .describe("orders", "Orders the customer has placed, newest first."),
        Resource::new("orders", "orders")
            .attribute("reference", Kind::String)
            .attribute("status", Kind::String)
            .attribute("total_cents", Kind::Integer)
            .attribute("currency", Kind::String)
            .attribute("created_at", Kind::Timestamp)
            .nullable()
            .belongs_to("customer", "customers", "customer_id")
            .describe("reference", "Shown to the customer on receipts and emails.")
            .describe_values(
                "status",
                "Where the order is in fulfilment.",
                [
                    ("pending", "Placed, awaiting payment"),
                    ("paid", "Paid, not yet shipped"),
                    ("shipped", "Handed to the courier"),
                    ("cancelled", "Cancelled before shipping"),
                ],
            )
            .describe(
                "total_cents",
                "The order total in the smallest unit of the currency.",
            )
            .describe("currency", "An ISO 4217 currency code.")
            .describe("customer", "The customer who placed the order."),
    ]
}

fn fusion_stack() -> FusionStack {
    let [customers, orders] = resources();
    // Versioning is on in the playground so Api-Version handling can be tried by hand.
    FusionStack::new(docs::describe(
        Config::new()
            .resource(customers)
            .resource(orders)
            // A tiny tier so the console can reach a 429 in a few clicks.
            .rate_limit_tier("sandbox", Tier::new(3, 60))
            // The conformance suite sends a few hundred guest requests a minute, so guests get
            // more than the default 60. Rate limiting itself is tried with the sandbox key.
            .rate_limit_tier("guest", Tier::new(1000, 60))
            // The seeded webhook endpoints are the playground's own receiver, on 127.0.0.1.
            .webhook_private_addresses(true)
            // The seeded keys are test keys with fixed values, which work wherever the playground runs.
            .test_keys_in_production(true)
            .versions(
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
    ))
}

fn main() -> ExitCode {
    configure().run()
}

laravel::db::migrations!(fn migrations = "database/migrations");

fn configure() -> laravel::foundation::ApplicationBuilder {
    let api = fusion_stack();
    let provider = api.clone();

    Application::configure()
        .with_migrations(migrations())
        .with_seeders(|seeders, _| {
            seeders.discover(env!("CARGO_CRATE_NAME"));
        })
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
            routing.api(|route| {
                route.post("/webhooks/receiver/{endpoint}", api::webhook_receiver);
                route.get("/webhooks", api::webhooks_overview);
                // The OpenAPI document. ?version=2026-06-01 for an older version.
                route.get("/openapi.json", fusion_stack::openapi::serve);
                // The changelog, as `api:changelog` generates it.
                route.get("/changelog.md", async || {
                    (
                        [(
                            laravel::http::header::CONTENT_TYPE,
                            "text/markdown; charset=utf-8",
                        )],
                        fusion_stack::docs::markdown(false),
                    )
                });
                // The API reference at /docs, with each version's document and the changelog.
                fusion_stack::docs::routes(route);
            });
            routing.api(move |route| {
                route.prefix("/v1").middleware(api).group(|route| {
                    route.get("/cache-key", api::cache_key);
                    route.post("/whoami", api::whoami);
                    route
                        .get("/customers", api::customers_index)
                        .middleware(CacheControl::new("private, max-age=10"));
                    route.post("/customers", api::customers_store);
                    route.get("/customers/{customer}", api::customers_show);
                    route.get("/customers/{customer}/orders", api::customer_orders);
                    route.get("/order-statuses", api::order_statuses);
                    // Orders include their customer, so customer changes flush these too.
                    route
                        .get("/orders", api::orders_index)
                        .middleware(CacheResponse::new(60).tags(["orders", "customers"]));
                    route.post("/orders", api::orders_store);
                    route.get("/orders/{order}", api::orders_show).middleware((
                        CacheControl::new("private, max-age=30"),
                        CacheResponse::new(60).tags(["orders:{order}", "customers"]),
                    ));
                    route
                        .post("/orders/{order}/cancel", api::orders_cancel)
                        .middleware(
                            RequiresScope::new("orders:write")
                                .describe("Change orders, such as cancelling them."),
                        );
                    route.post(
                        "/orders/{order}/resend-confirmation",
                        api::resend_confirmation,
                    );
                    route.get("/orders/{order}/summary", api::order_summary);
                    route.get("/orders/{order}/receipt", api::order_receipt);
                    route.get("/orders/{order}/invoice", api::order_invoice);
                });
            });
        })
}
