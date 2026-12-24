use laravel::db::Transaction;

pub async fn migrate(tx: &mut Transaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("api_keys", |table| {
            // When the key stops working by itself. Null never expires.
            table.timestamp("expires_at").nullable();
        })
        .await
}
