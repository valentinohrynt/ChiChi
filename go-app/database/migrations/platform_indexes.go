package migrations
import("context";"go.laravel.com/schema")
func platformIndexes(ctx context.Context)error{return schema.Alter(ctx,"chichi_automation_runs",func(t *schema.Blueprint){t.Index("rule_id","event_key");t.Index("rule_id","scope","created_at")})}
