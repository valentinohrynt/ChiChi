package migrations
import("context";"go.laravel.com/schema")
func createSocial(ctx context.Context)error{
 if e:=schema.Create(ctx,"chichi_social_comments",func(t *schema.Blueprint){t.ID();t.String("event_key").Length(64).Unique();t.String("gateway_id").Length(64);t.String("route_hash").Length(64);t.Text("ciphertext");t.Timestamps()});e!=nil{return e}
 return schema.Create(ctx,"chichi_social_actions",func(t *schema.Blueprint){t.String("id").Length(64).Unique();t.String("gateway_id").Length(64);t.String("route_hash").Length(64);t.String("kind").Length(16);t.BigInteger("comment_id").Nullable();t.Text("ciphertext");t.String("status").Length(20);t.String("actor").Length(100);t.String("external_id").Length(191).Nullable();t.Timestamps();t.Index("status","updated_at")})
}
