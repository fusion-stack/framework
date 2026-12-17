package fusionstack

import (
	"context"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// Version usage, as the PHP package's VersionUsage records it: one row in api_version_usage per
// client, version and day (UTC) the client used the version, so you can see who still uses a
// version before you retire it. The cache remembers each day's rows, so a client writes at most
// once a day per version.

// VersionUsageTable is the table usage rows go to.
const VersionUsageTable = "api_version_usage"

// recordUsage records that client used version today. Failures are left out of the response:
// usage is a record for you, not part of the request.
func recordUsage(ctx context.Context, client *ApiClient, version Version) {
	now := date.Now(ctx).UTC()
	day := now.Format(time.DateOnly)
	key := "fusion-stack:version-usage:" + day + ":" + digest(client.ID, version.String())
	tomorrow := now.Truncate(24 * time.Hour).Add(24 * time.Hour)
	first, err := cache.From(ctx).Add(ctx, key, true, tomorrow.Sub(now)+time.Second)
	if err != nil || !first {
		return
	}
	_, _ = db.Table(VersionUsageTable).InsertOrIgnore(ctx, db.Values{
		"client_id": client.ID, "version": version.String(), "date": day, "created_at": now,
	})
}

// versionUsageMigration creates the api_version_usage table, as the PHP package's migration does.
var versionUsageMigration = db.Migration{
	Name: "2026_11_30_000001_create_api_version_usage_table",
	Run: func(ctx context.Context) error {
		// One row per client, version and day (UTC) the client used the version.
		return schema.Create(ctx, VersionUsageTable, func(table *schema.Blueprint) {
			table.ID()
			table.String("client_id")
			table.String("version")
			table.Date("date")
			table.Timestamp("created_at").Nullable()
			table.Unique("client_id", "version", "date")
			table.Index("version", "date")
		})
	},
}
