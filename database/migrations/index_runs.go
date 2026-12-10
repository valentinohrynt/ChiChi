package migrations
import("context";"go.laravel.com/schema")
func createIndexRuns(ctx context.Context)error{return schema.Create(ctx,"chichi_index_runs",func(t *schema.Blueprint){t.String("id").Length(64).Unique();t.String("status").Length(20);t.Integer("items").Default(0);t.Timestamps();t.Index("status","updated_at")})}
