package migrations
import("context";"go.laravel.com/schema")
func automationActions(ctx context.Context)error{return schema.Alter(ctx,"chichi_tool_actions",func(t *schema.Blueprint){t.String("origin_revision").Length(64).Nullable()})}
