//! The playground's handlers, matching `workbench/php`'s controllers and routes.

use fusion_stack::errors::{ApiError, ApiErrorCode, ErrorCode};
use fusion_stack::query::{ApiQuery, Pagination};
use fusion_stack::response_cache;
use fusion_stack::webhooks::{self, Signer};
use laravel::db::{self, col, values};
use laravel::prelude::*;
use laravel::validation::InvalidInput;
use serde_json::{Map, Value, json};

/// The playground's own error codes, alongside the package's.
#[derive(Debug)]
pub struct OrderNotCancellable;

impl ErrorCode for OrderNotCancellable {
    fn code(&self) -> &str {
        "order_not_cancellable"
    }
    fn status(&self) -> u16 {
        409
    }
    fn title(&self) -> &str {
        "Order cannot be cancelled"
    }
    fn description(&self) -> &str {
        "The order has shipped or was already cancelled, so it cannot be cancelled."
    }
}

/// Offset pagination with a total, to show the other pagination style.
pub fn customers() -> ApiQuery {
    ApiQuery::new("customers")
        .includes(["orders"])
        .fields("customers", ["full_name", "email", "created_at", "orders"])
        .fields(
            "orders",
            [
                "reference",
                "status",
                "total_cents",
                "currency",
                "created_at",
                "customer",
            ],
        )
        .filter("email", ["eq"])
        .sorts(["full_name", "created_at"])
        .pagination(Pagination::Offset { total: true })
}

pub fn orders() -> ApiQuery {
    ApiQuery::new("orders")
        .includes(["customer"])
        .fields(
            "orders",
            [
                "reference",
                "status",
                "total_cents",
                "currency",
                "created_at",
                "customer",
            ],
        )
        .fields("customers", ["full_name", "email", "created_at", "orders"])
        .filter("status", ["eq", "in"])
        .filter("total_cents", ["gte", "lte", "gt", "lt"])
        .filter("currency", ["eq"])
        // `filter[search]=ada` matches the order reference or the customer's name.
        .filter_with("search", ["eq"], |query, _, value| {
            let customers = db::table("customers")
                .select(["id"])
                .filter(col("full_name").contains(value));
            query.filter(
                col("orders.reference").contains(value)
                    | col("orders.customer_id").is_in(customers),
            )
        })
        .describe("status", "pending, paid, shipped or cancelled.")
        .describe(
            "search",
            "Matches part of the order reference or the customer's name.",
        )
        .sorts(["created_at", "total_cents", "reference"])
        .default_sort("-created_at")
}

fn param(request: &Request, name: &str) -> String {
    request
        .current_route()
        .and_then(|route| route.param(name))
        .unwrap_or_default()
        .to_owned()
}

#[derive(db::FromRow)]
pub struct Order {
    pub id: i64,
    pub reference: String,
    pub status: String,
    pub total_cents: i64,
}

async fn order(request: &Request) -> laravel::Result<Order> {
    let id = param(request, "order");
    let found: Option<Order> = db::table("orders")
        .select(["id", "reference", "status", "total_cents"])
        .filter(col("id").eq(id))
        .first()
        .await?;
    found.ok_or_else(|| ApiError::not_found().into_error())
}

fn created(response: Response) -> Response {
    response.with_status(201)
}

pub async fn customers_index(request: Request) -> laravel::Result<Response> {
    customers().paginate(&request).await
}

pub async fn customers_show(request: Request) -> laravel::Result<Response> {
    let id = param(&request, "customer");
    customers().find(&request, id).await
}

pub async fn customer_orders(request: Request) -> laravel::Result<Response> {
    let id = param(&request, "customer");
    let exists = db::table("customers")
        .filter(col("id").eq(id.clone()))
        .exists()
        .await?;
    if !exists {
        return Err(ApiError::not_found().into_error());
    }
    orders()
        .scope(move |query, _| query.filter(col("orders.customer_id").eq(id.clone())))
        .paginate(&request)
        .await
}

/// The request body, or an empty object.
fn body(request: &Request) -> laravel::Result<Map<String, Value>> {
    request.parse::<Map<String, Value>>()
}

fn at<'a>(document: &'a Map<String, Value>, path: &str) -> Option<&'a Value> {
    let mut value = document.get(path.split('.').next()?)?;
    for key in path.split('.').skip(1) {
        value = value.get(key)?;
    }
    (!value.is_null()).then_some(value)
}

fn is_email(text: &str) -> bool {
    text.split_once('@').is_some_and(|(user, domain)| {
        !user.is_empty() && !domain.is_empty() && !domain.starts_with('.') && !text.contains(' ')
    })
}

pub async fn customers_store(request: Request) -> laravel::Result<Response> {
    let document = body(&request)?;
    let mut invalid = InvalidInput::new();
    match at(&document, "data.type") {
        None => invalid.add("data.type", "This field is required."),
        Some(kind) if kind != "customers" => invalid.add("data.type", "This field is invalid."),
        _ => &mut invalid,
    };
    let full_name = at(&document, "data.attributes.full_name");
    match full_name {
        None => invalid.add("data.attributes.full_name", "This field is required."),
        Some(Value::String(name)) if name.chars().count() > 255 => invalid.add(
            "data.attributes.full_name",
            "This field must not be greater than 255 characters.",
        ),
        Some(Value::String(_)) => &mut invalid,
        Some(_) => invalid.add("data.attributes.full_name", "This field must be a string."),
    };
    let email = at(&document, "data.attributes.email");
    match email {
        None => invalid.add("data.attributes.email", "This field is required."),
        Some(Value::String(email)) if is_email(email) => {
            let taken = db::table("customers")
                .filter(col("email").eq(email.clone()))
                .exists()
                .await?;
            if taken {
                invalid.add(
                    "data.attributes.email",
                    "This field has already been taken.",
                )
            } else {
                &mut invalid
            }
        }
        Some(_) => invalid.add(
            "data.attributes.email",
            "This field must be a valid email address.",
        ),
    };
    if !invalid.is_empty() {
        return Err(invalid.into());
    }

    let now = laravel::now().timestamp();
    let id = db::table("customers")
        .insert_get_id(
            values! {
                full_name: full_name.and_then(Value::as_str).unwrap_or_default(),
                email: email.and_then(Value::as_str).unwrap_or_default(),
                created_at: now,
                updated_at: now,
            },
            "id",
        )
        .await?;
    // The PHP playground's models flush their tags when they are saved.
    response_cache::flush(["customers".to_owned(), format!("customers:{id}")]).await?;
    Ok(created(customers().find(&request, id).await?))
}

pub async fn orders_index(request: Request) -> laravel::Result<Response> {
    orders().paginate(&request).await
}

pub async fn orders_show(request: Request) -> laravel::Result<Response> {
    let id = param(&request, "order");
    orders().find(&request, id).await
}

pub async fn orders_store(request: Request) -> laravel::Result<Response> {
    let document = body(&request)?;
    let mut invalid = InvalidInput::new();
    match at(&document, "data.type") {
        None => invalid.add("data.type", "This field is required."),
        Some(kind) if kind != "orders" => invalid.add("data.type", "This field is invalid."),
        _ => &mut invalid,
    };
    let total = at(&document, "data.attributes.total_cents");
    let total_cents = match total {
        None => {
            invalid.add("data.attributes.total_cents", "This field is required.");
            None
        }
        Some(value) => match value.as_i64().or_else(|| value.as_str()?.parse().ok()) {
            None => {
                invalid.add(
                    "data.attributes.total_cents",
                    "This field must be an integer.",
                );
                None
            }
            Some(total) if total < 0 => {
                invalid.add(
                    "data.attributes.total_cents",
                    "This field must be at least 0.",
                );
                None
            }
            Some(total) => Some(total),
        },
    };
    let currency = match at(&document, "data.attributes.currency") {
        None => {
            invalid.add("data.attributes.currency", "This field is required.");
            None
        }
        Some(value) => {
            let text = match value {
                Value::String(text) => Some(text.clone()),
                other => {
                    invalid.add("data.attributes.currency", "This field must be a string.");
                    Some(other.to_string())
                }
            };
            if text.as_ref().is_some_and(|text| text.chars().count() != 3) {
                invalid.add(
                    "data.attributes.currency",
                    "This field must be 3 characters.",
                );
                None
            } else {
                text.filter(|_| value.is_string())
            }
        }
    };
    let customer = match at(&document, "data.relationships.customer.data.id") {
        None => {
            invalid.add(
                "data.relationships.customer.data.id",
                "This field is required.",
            );
            None
        }
        Some(id) => {
            let id = id.as_str().map_or_else(|| id.to_string(), str::to_owned);
            if db::table("customers")
                .filter(col("id").eq(id.clone()))
                .exists()
                .await?
            {
                Some(id)
            } else {
                invalid.add(
                    "data.relationships.customer.data.id",
                    "This field is invalid.",
                );
                None
            }
        }
    };
    if !invalid.is_empty() {
        return Err(invalid.into());
    }

    let now = laravel::now().timestamp();
    let reference = format!("ORD-{}", laravel::str::random(8).to_uppercase());
    let id = db::table("orders")
        .insert_get_id(
            values! {
                customer_id: customer.unwrap_or_default().parse::<i64>().unwrap_or_default(),
                reference: reference,
                status: "pending",
                total_cents: total_cents.unwrap_or_default(),
                currency: currency.unwrap_or_default().to_uppercase(),
                created_at: now,
                updated_at: now,
            },
            "id",
        )
        .await?;
    response_cache::flush(["orders".to_owned(), format!("orders:{id}")]).await?;
    webhooks::Event::new(
        "order.created",
        orders().document(&request, id, &["customer"]).await?,
    )
    .dispatch()
    .await?;
    Ok(created(orders().find(&request, id).await?))
}

pub async fn orders_cancel(request: Request) -> laravel::Result<Response> {
    let order = order(&request).await?;
    if !matches!(order.status.as_str(), "pending" | "paid") {
        return Err(ApiError::new(
            OrderNotCancellable,
            format!(
                "Order {} is {}, so it cannot be cancelled.",
                order.reference, order.status
            ),
        )
        .into_error());
    }
    db::table("orders")
        .filter(col("id").eq(order.id))
        .update(values! { status: "cancelled", updated_at: laravel::now().timestamp() })
        .await?;
    response_cache::flush(["orders".to_owned(), format!("orders:{}", order.id)]).await?;
    webhooks::Event::new(
        "order.cancelled",
        orders().document(&request, order.id, &["customer"]).await?,
    )
    .dispatch()
    .await?;
    orders().find(&request, order.id).await
}

/// Reference data for clients to load once.
pub async fn order_statuses() -> Json<Value> {
    Json(json!({ "data": [
        { "status": "pending", "description": "Placed, awaiting payment", "cancellable": true },
        { "status": "paid", "description": "Paid, not yet shipped", "cancellable": true },
        { "status": "shipped", "description": "Handed to the courier", "cancellable": false },
        { "status": "cancelled", "description": "Cancelled before shipping", "cancellable": false },
    ]}))
}

#[laravel::input]
struct ResendConfirmation {
    email: Option<String>,
}

/// A plain action endpoint: validates its input and accepts the work.
pub async fn resend_confirmation(request: Request) -> laravel::Result<Response> {
    let order = order(&request).await?;
    let location = format!("{}/v1/orders/{}", request.origin(), order.id);
    let input: ResendConfirmation = request.parse()?;
    let email = input
        .email
        .unwrap_or_else(|| "customer@example.test".to_owned());
    if !is_email(&email) {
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

pub async fn order_summary(request: Request) -> laravel::Result<Json<Value>> {
    let order = order(&request).await?;
    Ok(Json(
        json!({ "reference": order.reference, "total_cents": order.total_cents }),
    ))
}

pub async fn order_receipt(request: Request) -> laravel::Result<Json<Value>> {
    let order = order(&request).await?;
    Ok(Json(json!({
        "reference": order.reference,
        "lines": [{ "description": "Order total", "amount_cents": order.total_cents }],
    })))
}

pub async fn order_invoice(request: Request) -> laravel::Result<Json<Value>> {
    let order = order(&request).await?;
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
    let order = order(&request).await?;
    Ok(Response::new(Json(json!({
        "reference": order.reference,
        "amount_cents": order.total_cents,
        "served_by": "legacy controller",
    })))
    .with_header("content-type", "application/json"))
}

/// A webhook receiver, as an app consuming this API would write one: it checks the signature with
/// the endpoint's secret and keeps the last 20 events it accepted.
pub async fn webhook_receiver(mut request: Request) -> laravel::Result<Response> {
    let endpoint = param(&request, "endpoint")
        .parse::<i64>()
        .unwrap_or_default();
    let secret = webhooks::secret(endpoint).await?;
    request.load_input().await?;
    let body = request
        .content()
        .map(|bytes| String::from_utf8_lossy(bytes).into_owned())
        .unwrap_or_default();
    let now = laravel::now().timestamp().as_second();
    if !Signer::verify(&body, request.header(Signer::HEADER), &secret, 300, now) {
        return Ok(Response::new((
            StatusCode::BAD_REQUEST,
            Json(json!({ "message": "Invalid signature." })),
        )));
    }
    let mut received: Vec<Value> = laravel::cache::get("playground.webhooks")
        .await?
        .unwrap_or_default();
    received.insert(
        0,
        json!({
            "endpoint": endpoint,
            "webhook_id": request.header("webhook-id"),
            "body": serde_json::from_str::<Value>(&body).unwrap_or(Value::Null),
        }),
    );
    received.truncate(20);
    laravel::cache::put("playground.webhooks", received, 3650.days()).await?;
    Ok(Response::new(StatusCode::NO_CONTENT))
}

/// The webhook endpoints, their latest deliveries, and what the receiver accepted.
pub async fn webhooks_overview() -> laravel::Result<Json<Value>> {
    let endpoints: Vec<WebhookEndpoint> = db::table("webhook_endpoints")
        .select([
            "id",
            "url",
            "description",
            "events",
            "version",
            "active",
            "consecutive_failures",
        ])
        .order_by("id")
        .get()
        .await?;
    let deliveries: Vec<WebhookDelivery> = db::table("webhook_deliveries")
        .select([
            "id",
            "event_id",
            "event_type",
            "webhook_endpoint_id",
            "status",
            "attempts",
            "response_status",
            "duration_ms",
            "error",
        ])
        .order_by(col("id").desc())
        .limit(10)
        .get()
        .await?;
    let received: Vec<Value> = laravel::cache::get("playground.webhooks")
        .await?
        .unwrap_or_default();
    Ok(Json(json!({
        "endpoints": endpoints.into_iter().map(|endpoint| json!({
            "id": endpoint.id,
            "url": endpoint.url,
            "description": endpoint.description,
            "events": serde_json::from_str::<Value>(&endpoint.events).unwrap_or(Value::Null),
            "version": endpoint.version,
            "active": endpoint.active != 0,
            "consecutive_failures": endpoint.consecutive_failures,
        })).collect::<Vec<_>>(),
        "deliveries": deliveries.into_iter().map(|delivery| json!({
            "id": delivery.id,
            "event_id": delivery.event_id,
            "event_type": delivery.event_type,
            "webhook_endpoint_id": delivery.webhook_endpoint_id,
            "status": delivery.status,
            "attempts": delivery.attempts,
            "response_status": delivery.response_status,
            "duration_ms": delivery.duration_ms,
            "error": delivery.error,
        })).collect::<Vec<_>>(),
        "received": received,
    })))
}

#[derive(db::FromRow)]
pub struct WebhookEndpoint {
    pub id: i64,
    pub url: String,
    pub description: Option<String>,
    pub events: String,
    pub version: Option<String>,
    pub active: i64,
    pub consecutive_failures: i64,
}

#[derive(db::FromRow)]
pub struct WebhookDelivery {
    pub id: i64,
    pub event_id: String,
    pub event_type: String,
    pub webhook_endpoint_id: i64,
    pub status: String,
    pub attempts: i64,
    pub response_status: Option<i64>,
    pub duration_ms: Option<i64>,
    pub error: Option<String>,
}

/// The request's client. The handler turns guests away itself, after the idempotency key is looked
/// up, to show that a 401 is not stored: send it twice with one Idempotency-Key.
pub async fn whoami(request: Request) -> laravel::Result<Json<Value>> {
    let client = fusion_stack::auth::client(&request).ok_or_else(|| {
        ApiError::new(
            ApiErrorCode::Unauthenticated,
            "Authenticate to use this endpoint.",
        )
        .into_error()
    })?;
    Ok(Json(json!({ "client": client.id })))
}

/// The response cache key for the request, and what it is made of, to see what a request
/// shares a cached response with.
pub async fn cache_key(request: Request) -> Json<Value> {
    let (key, parts) = response_cache::cache_key(&request);
    Json(json!({ "key": key, "parts": parts }))
}
