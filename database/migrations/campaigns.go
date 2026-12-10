package migrations
import("context";"go.laravel.com/schema")
func createCampaigns(ctx context.Context)error{
 if e:=schema.Create(ctx,"chichi_campaign_consents",func(t *schema.Blueprint){t.String("scope").Length(64).Unique();t.Boolean("allowed").Default(false);t.Text("ciphertext");t.Timestamps()});e!=nil{return e}
 if e:=schema.Create(ctx,"chichi_campaigns",func(t *schema.Blueprint){t.String("id").Length(64).Unique();t.String("name").Length(100);t.String("state").Length(24);t.Text("ciphertext");t.Timestamp("due_at");t.Timestamps();t.Index("state","due_at")});e!=nil{return e}
 return schema.Create(ctx,"chichi_campaign_targets",func(t *schema.Blueprint){t.String("id").Length(64).Unique();t.String("campaign_id").Length(64);t.String("scope").Length(64);t.BigInteger("message_id");t.String("route_hash").Length(64);t.String("state").Length(24);t.String("remote_id").Length(191).Nullable();t.Timestamps();t.Index("scope");t.Index("campaign_id","state")})
}
