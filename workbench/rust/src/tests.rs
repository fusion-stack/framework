//! The playground's API through fusion_stack::testing, as an application's own tests would use it.

use fusion_stack::CacheResponse;
use fusion_stack::auth::api_keys;
use fusion_stack::errors::ApiErrorCode;
use fusion_stack::testing::{ApiRequest, ApiResponse, assert_round_trip};
use laravel::testing::TestResponse;
use laravel::testing::prelude::*;
use serde_json::Value;

use crate::versioning::RenameCustomerNameToFullName;

fn app() -> Application {
    builder().create()
}

fn builder() -> laravel::foundation::ApplicationBuilder {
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

async fn whoami(app: &Application, path: &str, key: &str) -> TestResponse {
    app.post(path)
        .api_version("2026-11-30.atlas")
        .api_key(key)
        .json(json!({}))
        .await
}

#[laravel::test(app = app)]
async fn an_api_key_stops_working_the_moment_it_expires(app: Application) {
    app.freeze_time();
    let expires_at = (laravel::now() + 30.days()).timestamp();
    let key = |name: &str, expires_at| api_keys::Issue {
        name: name.to_owned(),
        expires_at,
        ..Default::default()
    };
    api_keys::insert("fs_live_expiring", key("CI", Some(expires_at)))
        .await
        .unwrap();
    api_keys::insert("fs_live_forever", key("Billing", None))
        .await
        .unwrap();

    app.travel_to(expires_at - 1.second());
    whoami(&app, "/v1/whoami", "fs_live_expiring")
        .await
        .assert_ok();

    app.travel_to(expires_at);
    whoami(&app, "/v1/whoami", "fs_live_expiring")
        .await
        .assert_status(401);
    whoami(&app, "/v1/whoami", "fs_live_forever")
        .await
        .assert_ok();
}

#[laravel::test(app = app)]
async fn guests_at_different_addresses_do_not_share_a_key(app: Application) {
    let body = json!({ "data": { "type": "customers", "attributes": {
        "full_name": "Grace Hopper", "email": "grace@example.org",
    } } });
    let create = |ip: [u8; 4]| {
        app.post("/v1/customers")
            .with_ip(ip)
            .api_version("2026-11-30.atlas")
            .idempotency_key("create-grace")
            .json(&body)
    };
    let first = create([203, 0, 113, 7]).await;
    first.assert_created().assert_not_idempotent_replay();
    // Someone else who sends the same key, path and body is not handed the first guest's
    // response: their request runs, and finds the email taken.
    create([198, 51, 100, 9])
        .await
        .assert_not_idempotent_replay()
        .assert_unprocessable();
    create([203, 0, 113, 7])
        .await
        .assert_created()
        .assert_idempotent_replay()
        .assert_json(first.json());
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

/// A user of the application's own, signed in by Laravel's guards rather than as an API client.
#[derive(Clone)]
struct Member(i64);

impl laravel::auth::Authenticatable for Member {
    type Id = i64;

    fn auth_id(&self) -> i64 {
        self.0
    }

    fn auth_password(&self) -> Option<&laravel::hash::PasswordHash> {
        None
    }

    fn remember_token(&self) -> Option<&str> {
        None
    }
}

/// The playground with routes that answer with the signed-in member: two cached ones, one per
/// caller and one shared, and a write.
fn app_with_member_routes() -> Application {
    async fn me(request: Request) -> Json<Value> {
        // Asking for a member fails for a guest here, as no session guard logs members in.
        let member: Option<Member> = request.user().await.ok().flatten();
        Json(json!({ "member": member.map(|member| member.0) }))
    }

    builder()
        .with_routing(|routing, _| {
            routing.api(|route| {
                route
                    .prefix("/v1")
                    .middleware(crate::fusion_stack())
                    .group(|route| {
                        route.get("/me", me).middleware(CacheResponse::new(60));
                        route.post("/me", me);
                        route
                            .get("/me/shared", me)
                            .middleware(CacheResponse::new(60).shared());
                    });
            });
        })
        .create()
}

#[laravel::test(app = app_with_member_routes)]
async fn a_signed_in_user_without_a_client_never_shares_the_guest_cache_entry(app: Application) {
    let (ada, grace) = (Member(1), Member(2));

    // Neither response is stored, so each member gets their own.
    app.get("/v1/me")
        .acting_as(&ada)
        .await
        .assert_ok()
        .assert_header_missing("x-response-cache")
        .assert_json(json!({ "member": 1 }));
    app.get("/v1/me")
        .acting_as(&grace)
        .await
        .assert_ok()
        .assert_header_missing("x-response-cache")
        .assert_json(json!({ "member": 2 }));

    // Guests still share an entry, which no member's response was stored in.
    app.get("/v1/me")
        .await
        .assert_header("x-response-cache", "miss")
        .assert_json(json!({ "member": null }));
    app.get("/v1/me")
        .await
        .assert_header("x-response-cache", "hit");
    app.get("/v1/me")
        .acting_as(&ada)
        .await
        .assert_header_missing("x-response-cache")
        .assert_json(json!({ "member": 1 }));

    // An API client has its own entry, as before.
    app.get("/v1/me")
        .api_key("fs_test_playground_read")
        .await
        .assert_header("x-response-cache", "miss");
    app.get("/v1/me")
        .api_key("fs_test_playground_read")
        .await
        .assert_header("x-response-cache", "hit");

    // A shared entry is for every caller, signed in or not.
    app.get("/v1/me/shared")
        .acting_as(&ada)
        .await
        .assert_header("x-response-cache", "miss");
    app.get("/v1/me/shared")
        .acting_as(&grace)
        .await
        .assert_header("x-response-cache", "hit");
}

#[laravel::test(app = app_with_member_routes)]
async fn a_signed_in_user_without_a_client_is_never_replayed_a_stored_response(app: Application) {
    let (ada, grace) = (Member(1), Member(2));

    // Neither response is stored, so the same key gets each member their own.
    app.post("/v1/me")
        .acting_as(&ada)
        .idempotency_key("same-key")
        .await
        .assert_ok()
        .assert_not_idempotent_replay()
        .assert_json(json!({ "member": 1 }));
    app.post("/v1/me")
        .acting_as(&grace)
        .idempotency_key("same-key")
        .await
        .assert_ok()
        .assert_not_idempotent_replay()
        .assert_json(json!({ "member": 2 }));

    // Guests still share a scope, which no member's response was stored in.
    app.post("/v1/me")
        .idempotency_key("same-key")
        .await
        .assert_not_idempotent_replay()
        .assert_json(json!({ "member": null }));
    app.post("/v1/me")
        .idempotency_key("same-key")
        .await
        .assert_idempotent_replay();
    app.post("/v1/me")
        .acting_as(&ada)
        .idempotency_key("same-key")
        .await
        .assert_not_idempotent_replay()
        .assert_json(json!({ "member": 1 }));

    // An API client has its own scope, as before.
    app.post("/v1/me")
        .api_key("fs_test_playground_write")
        .idempotency_key("same-key")
        .await
        .assert_not_idempotent_replay();
    app.post("/v1/me")
        .api_key("fs_test_playground_write")
        .idempotency_key("same-key")
        .await
        .assert_idempotent_replay();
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
