//! The playground's seed data: the same structure as `workbench/php`'s DatabaseSeeder (five
//! customers with three orders each, order 1 shipped and order 2 pending), with fixed values
//! instead of random ones.

use fusion_stack::auth::api_keys;
use fusion_stack::webhooks;
use laravel::db::{self, seeder, values};

const CUSTOMERS: [(&str, &str); 5] = [
    ("Delores Crooks", "delores@example.org"),
    ("Marcus Webb", "marcus@example.org"),
    ("Priya Shah", "priya@example.org"),
    ("Tomasz Nowak", "tomasz@example.net"),
    ("Amara Okafor", "amara@example.com"),
];

const STATUSES: [&str; 4] = ["pending", "paid", "shipped", "cancelled"];

/// Seed the playground's database.
#[seeder(default)]
pub async fn database() -> laravel::Result<()> {
    let now = laravel::now().timestamp();
    for (index, (full_name, email)) in CUSTOMERS.into_iter().enumerate() {
        let customer_id = db::table("customers")
            .insert_get_id(
                values! { full_name: full_name, email: email, created_at: now, updated_at: now },
                "id",
            )
            .await?;
        for order in 0..3_usize {
            let number = index * 3 + order;
            let status = match number {
                0 => "shipped",
                1 => "pending",
                _ => STATUSES[number % STATUSES.len()],
            };
            let reference = format!("ORD-{}", reference(number));
            let total_cents = 500 + i64::try_from(number * 7919 % 49_500).unwrap_or_default();
            db::table("orders")
                .insert(values! {
                    customer_id: customer_id,
                    reference: reference,
                    status: status,
                    total_cents: total_cents,
                    currency: "GBP",
                    created_at: now,
                    updated_at: now,
                })
                .await?;
        }
    }

    // Keys with fixed values for the request console. Real keys come from api_keys::issue().
    for (plain, name, scopes, version, tier) in [
        (
            "fs_test_playground_read",
            "Read only",
            &["orders:read", "customers:read"][..],
            "2026-11-30.atlas",
            None,
        ),
        (
            "fs_test_playground_write",
            "Read and write",
            &["orders:*", "customers:*"][..],
            "2026-11-30.atlas",
            None,
        ),
        (
            "fs_test_playground_pinned",
            "Pinned to 2026-06-01",
            &["*"][..],
            "2026-06-01",
            None,
        ),
        (
            "fs_test_playground_sandbox",
            "Sandbox tier: 3 requests a minute",
            &["*"][..],
            "2026-11-30.atlas",
            Some("sandbox"),
        ),
    ] {
        api_keys::insert(
            plain,
            api_keys::Issue {
                name: name.to_owned(),
                scopes: scopes.iter().map(|scope| (*scope).to_owned()).collect(),
                version: Some(version.to_owned()),
                rate_limit_tier: tier.map(str::to_owned),
                expires_at: None,
                test: true,
            },
        )
        .await?;
    }

    // Endpoints on the playground's own receiver (/webhooks/receiver/{endpoint}), which checks
    // signatures. The queue is sync, so creating or cancelling an order delivers straight away.
    let base = format!(
        "http://127.0.0.1:{}",
        std::env::var("PORT").unwrap_or_else(|_| "8010".to_owned())
    );
    webhooks::register(
        &format!("{base}/webhooks/receiver/1"),
        &["order.*"],
        Some("2026-11-30.atlas"),
        Some("Latest version, every order event"),
    )
    .await?;
    webhooks::register(
        &format!("{base}/webhooks/receiver/2"),
        &["order.cancelled"],
        Some("2026-06-01"),
        Some("Pinned to 2026-06-01, cancellations only"),
    )
    .await?;
    Ok(())
}

/// Eight upper-case letters and digits, different for each order, as PHP's Str::random makes.
fn reference(number: usize) -> String {
    const ALPHABET: &[u8] = b"ABCDEFGHJKLMNPQRSTUVWXYZ23456789";
    let mut state = (number as u64 + 1).wrapping_mul(0x9E37_79B9_7F4A_7C15);
    (0..8)
        .map(|_| {
            state ^= state >> 29;
            state = state.wrapping_mul(0xBF58_476D_1CE4_E5B9);
            char::from(ALPHABET[(state % ALPHABET.len() as u64) as usize])
        })
        .collect()
}
