package migrations
import("context";"go.laravel.com/schema")
func createOperatorMedia(ctx context.Context)error{
 return schema.Create(ctx,"chichi_operator_media",func(t *schema.Blueprint){
  t.String("id").Length(36).Unique();t.String("scope").Length(64);t.BigInteger("message_id")
  t.String("kind").Length(16);t.String("status").Length(32);t.String("remote_id").Length(191).Nullable();t.Timestamps();t.Index("scope","status")
 })
}
