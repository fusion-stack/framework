use laravel::db::AnyTransaction;

pub async fn migrate(tx: &mut AnyTransaction<'_>) -> laravel::Result<()> {
    tx.schema()
        .create("customers", |table| {
            table.id();
            table.string("full_name");
            table.string("email").unique();
            table.timestamps();
        })
        .await?;

    tx.schema()
        .create("orders", |table| {
            table.id();
            table.foreign_id("customer_id").constrained();
            table.string("reference").unique();
            table.string("status");
            table.integer("total_cents");
            table.char("currency").length(3);
            table.timestamps();
        })
        .await
}
