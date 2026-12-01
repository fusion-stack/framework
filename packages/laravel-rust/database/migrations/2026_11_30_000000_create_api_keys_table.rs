use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("api_keys", |table| {
            table.id();
            table.string("name");
            // `fs_live_` or `fs_test_`, and the key's last four characters, to recognise a key
            // without storing it. Only a SHA-256 hash of the whole key is kept.
            table.string("prefix").length(16);
            table.string("hint").length(4);
            table.char("token_hash").length(64).unique();
            table.json("scopes").nullable();
            table.string("version").nullable();
            table.string("rate_limit_tier").nullable();
            table.nullable_morphs("owner");
            table.timestamp("last_used_at").nullable();
            table.timestamp("revoked_at").nullable();
            table.timestamps();
        })
        .await
}
