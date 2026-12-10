package migrations
import("context";"go.laravel.com/schema")
func addPrivateReply(ctx context.Context)error{return schema.Alter(ctx,"chichi_messages",func(t *schema.Blueprint){t.String("private_source").Length(64).Nullable();t.String("private_revision").Length(64).Nullable()})}
