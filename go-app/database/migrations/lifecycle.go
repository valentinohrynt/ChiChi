package migrations
import("context";"go.laravel.com/schema")
func addMessageLifecycle(ctx context.Context)error{
 return schema.Alter(ctx,"chichi_messages",func(t *schema.Blueprint){
  t.String("chat_key").Length(64).Nullable();t.String("remote_change").Length(16).Nullable();t.String("outgoing_change").Length(16).Nullable();t.String("receipt").Length(16).Nullable()
  t.Index("gateway_id","chat_key","outgoing_id")
 })
}
