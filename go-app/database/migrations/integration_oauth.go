package migrations
import("context";"go.laravel.com/schema")
func integrationOAuth(ctx context.Context)error{
 if e:=schema.Create(ctx,"chichi_oauth_states",func(t *schema.Blueprint){t.String("state_hash").Length(64).Unique();t.String("tool_id").Length(64);t.String("revision").Length(64);t.Text("ciphertext");t.Timestamp("expires_at");t.Index("expires_at")});e!=nil{return e}
 return schema.Create(ctx,"chichi_oauth_tokens",func(t *schema.Blueprint){t.String("tool_id").Length(64).Unique();t.String("revision").Length(64);t.Text("ciphertext");t.Timestamp("expires_at")})
}
