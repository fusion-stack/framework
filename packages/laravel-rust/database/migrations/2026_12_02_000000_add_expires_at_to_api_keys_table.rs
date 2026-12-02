use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .alter("api_keys", |table| {
            // When the key stops working by itself. Null never expires.
            table.timestamp("expires_at").nullable();
        })
        .await
}
