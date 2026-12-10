package migrations
import("context";"go.laravel.com/schema")
func createMemoryMetrics(ctx context.Context)error{
 if err:=schema.Alter(ctx,"chichi_messages",func(t *schema.Blueprint){t.Text("transcript").Nullable()});err!=nil{return err}
 return schema.Create(ctx,"chichi_ai_usage",func(t *schema.Blueprint){
  t.ID();t.String("provider").Length(20);t.String("model").Length(191);t.Integer("http_status");t.BigInteger("duration_ms");t.BigInteger("input_tokens").Nullable();t.BigInteger("output_tokens").Nullable();t.Timestamp("created_at");t.Index("created_at")
 })
}
