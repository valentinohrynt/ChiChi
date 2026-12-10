package migrations
import("context";"go.laravel.com/schema")
func platformFeedback(ctx context.Context)error{
 if e:=schema.Create(ctx,"chichi_pipeline_events",func(t *schema.Blueprint){t.ID();t.String("scope").Length(64);t.String("gateway_id").Length(64);t.String("from_stage").Length(24);t.String("to_stage").Length(24);t.Timestamp("created_at");t.Index("scope");t.Index("created_at","to_stage")});e!=nil{return e}
 return schema.Create(ctx,"chichi_feedback",func(t *schema.Blueprint){t.String("token_hash").Length(64).Unique();t.String("scope").Length(64);t.BigInteger("message_id").Unique();t.String("gateway_id").Length(64);t.String("agent_id").Length(64).Nullable();t.Integer("rating").Nullable();t.Timestamp("expires_at");t.Timestamp("submitted_at").Nullable();t.Timestamp("created_at");t.Index("scope");t.Index("submitted_at")})
}
