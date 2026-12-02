//! The playground's API through fusion_stack::testing, as an application's own tests would use it.

use fusion_stack::errors::ApiErrorCode;
use fusion_stack::testing::{ApiRequest, ApiResponse, assert_round_trip};
use laravel::testing::prelude::*;

use crate::versioning::RenameCustomerNameToFullName;

fn app() -> Application {
    crate::configure()
        .for_testing(env!("CARGO_MANIFEST_DIR"))
        .with_envs([
            (
                "DATABASE_URL",
                concat!(
                    "sqlite://",
                    env!("CARGO_MANIFEST_DIR"),
                    "/../../target/playground-test.sqlite?mode=rwc"
                ),
            ),
            ("CACHE_STORE", "memory"),
            // The same key for every test's application: the seeded webhook endpoints' secrets are
            // encrypted once, and each application would otherwise get a key of its own.
            (
                "APP_KEY",
                "base64:a2tra2tra2tra2tra2tra2tra2tra2tra2tra2tra2s=",
            ),
            ("QUEUE_CONNECTION", "sync"),
        ])
        .refresh_database()
        .seed_once(crate::seeders::database)
        .create()
}

#[laravel::test(app = app)]
async fn lists_orders_in_the_deprecated_default_version(app: Application) {
    app.get("/v1/orders?page[size]=2")
        .await
        .assert_json_api_collection(Some("orders"), Some(2))
        .assert_deprecated(Some("2027-06-01"));
}

#[laravel::test(app = app)]
async fn each_version_has_its_own_shape(app: Application) {
    let shape = |name: &str| {
        // Key order does not matter: the response sends `id` first.
        json!({ "data": { "type": "string", "id": "string", "attributes": {
            name: "string", "email": "string", "created_at": "string",
        } } })
    };
    app.get("/v1/customers/1")
        .api_version("2026-11-30.atlas")
        .await
        .assert_json_api_resource(Some("customers"), Some("1"))
        .assert_not_deprecated()
        .assert_shape(shape("full_name"));
    app.get("/v1/customers/1")
        .api_version("2026-06-01")
        .await
        .assert_shape(shape("name"));
}

#[laravel::test(app = app)]
async fn errors_carry_their_code(app: Application) {
    app.get("/v1/orders/999999")
        .await
        .assert_api_error(ApiErrorCode::NotFound);
    app.get("/v1/orders")
        .api_version("2025-12-01")
        .await
        .assert_api_error("api_version_retired")
        .assert_status(410);
}

#[laravel::test(app = app)]
async fn a_retry_with_the_same_key_is_replayed(app: Application) {
    let body = json!({ "data": { "type": "customers", "attributes": {
        "full_name": "Ada Lovelace", "email": "ada@example.org",
    } } });
    let first = app
        .post("/v1/customers")
        .api_version("2026-11-30.atlas")
        .idempotency_key("create-ada")
        .json(&body)
        .await;
    first
        .assert_created()
        .assert_json_api_resource(Some("customers"), None)
        .assert_not_idempotent_replay();
    app.post("/v1/customers")
        .api_version("2026-11-30.atlas")
        .idempotency_key("create-ada")
        .json(&body)
        .await
        .assert_created()
        .assert_idempotent_replay()
        .assert_json(first.json());
}

/// A receiver that answers every request with a redirect to itself, and counts them.
fn redirecting_receiver() -> (String, std::sync::Arc<std::sync::atomic::AtomicUsize>) {
    use std::io::{Read, Write};
    use std::sync::atomic::{AtomicUsize, Ordering};

    let listener = std::net::TcpListener::bind("127.0.0.1:0").expect("a free port");
    let base = format!("http://{}", listener.local_addr().expect("the port"));
    let requests = std::sync::Arc::new(AtomicUsize::new(0));
    let (counter, location) = (requests.clone(), format!("{base}/internal"));
    std::thread::spawn(move || {
        for mut stream in listener.incoming().flatten() {
            counter.fetch_add(1, Ordering::SeqCst);
            // The delivery is small enough to arrive in one read.
            let _ = stream.read(&mut [0; 8192]);
            let _ = stream.write_all(
                format!("HTTP/1.1 307 Temporary Redirect\r\nLocation: {location}\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
                    .as_bytes(),
            );
        }
    });
    (base, requests)
}

#[laravel::test(app = app)]
async fn webhook_deliveries_do_not_follow_redirects(app: Application) {
    use std::sync::atomic::Ordering;

    let (base, requests) = redirecting_receiver();
    let endpoint =
        fusion_stack::webhooks::register(&format!("{base}/hooks"), &["order.created"], None, None)
            .await
            .expect("the endpoint");

    app.post("/v1/orders")
        .api_version("2026-11-30.atlas")
        .json(json!({ "data": { "type": "orders", "attributes": { "total_cents": 100, "currency": "usd" },
            "relationships": { "customer": { "data": { "type": "customers", "id": "1" } } } } }))
        .await
        .assert_created();

    let overview = app.get("/webhooks").await.json();
    let delivery = overview["deliveries"]
        .as_array()
        .into_iter()
        .flatten()
        .find(|delivery| delivery["webhook_endpoint_id"] == json!(endpoint))
        .cloned()
        .expect("the endpoint's delivery");
    assert_eq!(delivery["status"], "failed");
    assert_eq!(delivery["response_status"], 307);
    assert_eq!(
        requests.load(Ordering::SeqCst),
        1,
        "the redirect was followed"
    );
}

#[laravel::test]
fn the_rename_round_trips() {
    let old = assert_round_trip(
        &RenameCustomerNameToFullName,
        &json!({ "data": { "type": "customers", "id": "1", "attributes": { "full_name": "Ada" } } }),
    );
    assert_eq!(old["data"]["attributes"], json!({ "name": "Ada" }));
}
