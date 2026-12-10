package migrations
import("context";"go.laravel.com/schema")
func createFinance(ctx context.Context)error{
 if e:=schema.Alter(ctx,"chichi_ai_usage",func(t *schema.Blueprint){t.BigInteger("reported_cost_microusd").Nullable()});e!=nil{return e}
 if e:=schema.Create(ctx,"chichi_billing_entries",func(t *schema.Blueprint){t.String("id").Length(64).Unique();t.String("provider").Length(32);t.String("reference").Length(191);t.String("period_start").Length(10);t.String("period_end").Length(10);t.BigInteger("amount_microusd");t.Timestamp("created_at");t.Index("provider","period_start")});e!=nil{return e}
 return schema.Create(ctx,"chichi_revenue_entries",func(t *schema.Blueprint){t.String("id").Length(64).Unique();t.String("request_id").Length(64);t.String("scope").Length(64);t.String("gateway_id").Length(64);t.String("reference").Length(191);t.String("currency").Length(3);t.BigInteger("amount_minor");t.String("booked_date").Length(10);t.Timestamp("created_at");t.Index("scope");t.Index("booked_date","currency")})
}
