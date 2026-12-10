package migrations
import("context";"go.laravel.com/schema")
func createBusinessRequests(ctx context.Context)error{
 return schema.Create(ctx,"chichi_requests",func(t *schema.Blueprint){
  t.String("id").Length(64).Unique();t.String("scope").Length(64);t.String("gateway_id").Length(64)
  t.BigInteger("review_message_id").Unique();t.BigInteger("confirmation_message_id").Nullable()
  t.String("kind").Length(20);t.String("status").Length(24);t.String("code_hash").Length(64)
  t.Text("details");t.String("route_hash").Length(64);t.String("external_id").Length(191).Nullable()
  t.Timestamp("expires_at");t.Timestamps();t.Index("scope","status");t.Index("scope","code_hash")
 })
}
