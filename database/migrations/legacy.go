package migrations
import("context";"go.laravel.com/schema")
func createLegacyKeys(ctx context.Context)error{return schema.Create(ctx,"chichi_legacy_keys",func(t *schema.Blueprint){t.String("event_key").Length(64).Unique();t.Timestamp("created_at")})}
