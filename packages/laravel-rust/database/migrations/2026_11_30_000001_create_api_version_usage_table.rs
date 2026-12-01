use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    // One row per client, version and day (UTC) the client used the version.
    tx.schema()
        .create("api_version_usage", |table| {
            table.id();
            table.string("client_id");
            table.string("version");
            table.date("date");
            table.timestamp("created_at").nullable();
            table.unique(["client_id", "version", "date"]);
            table.index(["version", "date"]);
        })
        .await
}
