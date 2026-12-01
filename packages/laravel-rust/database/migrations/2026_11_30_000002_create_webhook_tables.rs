use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("webhook_endpoints", |table| {
            table.id();
            table.string("url").length(2048);
            table.string("description").nullable();
            // Encrypted with the application key: it signs every delivery, so it must be readable.
            table.text("secret");
            // Event types, with patterns such as `order.*`; `*` for every event.
            table.json("events");
            table.string("version").nullable();
            table.boolean("active").default(true);
            // Deliveries that ran out of retries since the last success.
            table.integer("consecutive_failures").default(0);
            table.timestamp("disabled_at").nullable();
            table.nullable_morphs("owner");
            table.timestamps();
        })
        .await?;

    // One row per event and endpoint. The payload is kept in the latest version's shape and
    // transformed to the endpoint's version when it is sent.
    tx.schema()
        .create("webhook_deliveries", |table| {
            table.id();
            table.string("event_id");
            table.string("event_type");
            table
                .foreign_id("webhook_endpoint_id")
                .constrained()
                .cascade_on_delete();
            table.json("payload");
            table.string("status").default("pending");
            table.small_integer("attempts").default(0);
            table.small_integer("response_status").nullable();
            table.integer("duration_ms").nullable();
            table.text("error").nullable();
            table.timestamp("delivered_at").nullable();
            table.timestamps();
            table.unique(["event_id", "webhook_endpoint_id"]);
            table.index(["webhook_endpoint_id", "created_at"]);
        })
        .await
}
