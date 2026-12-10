package migrations
import("context";"go.laravel.com/schema")
func createPlatform(ctx context.Context)error{
 if e:=schema.Alter(ctx,"chichi_messages",func(t *schema.Blueprint){t.Index("created_at")});e!=nil{return e}
 if e:=schema.Create(ctx,"chichi_custom_tools",func(t *schema.Blueprint){t.String("id").Length(64).Unique();t.String("revision").Length(64);t.Text("ciphertext");t.Boolean("enabled").Default(false);t.Timestamps()});e!=nil{return e}
 if e:=schema.Create(ctx,"chichi_tool_actions",func(t *schema.Blueprint){t.String("id").Length(64).Unique();t.String("event_key").Length(64);t.String("scope").Length(64);t.String("tool_id").Length(64);t.String("revision").Length(64);t.String("agent_id").Length(64);t.String("state").Length(24);t.Text("ciphertext");t.Timestamps();t.Index("scope");t.Index("state","updated_at")});e!=nil{return e}
 if e:=schema.Create(ctx,"chichi_tool_usage",func(t *schema.Blueprint){t.ID();t.String("tool_id").Length(64);t.String("agent_id").Length(64);t.String("state").Length(24);t.BigInteger("duration_ms");t.Timestamp("created_at");t.Index("created_at")});e!=nil{return e}
 if e:=schema.Create(ctx,"chichi_contacts",func(t *schema.Blueprint){t.String("scope").Length(64).Unique();t.String("gateway_id").Length(64);t.Text("ciphertext");t.String("revision").Length(64);t.String("group_id").Length(64).Nullable();t.String("assignee").Length(64).Nullable();t.String("stage").Length(24).Default("new");t.Timestamps();t.Index("group_id");t.Index("stage","updated_at")});e!=nil{return e}
 if e:=schema.Create(ctx,"chichi_automation_rules",func(t *schema.Blueprint){t.String("id").Length(64).Unique();t.String("revision").Length(64);t.Text("ciphertext");t.Boolean("enabled").Default(false);t.Timestamps()});e!=nil{return e}
 return schema.Create(ctx,"chichi_automation_runs",func(t *schema.Blueprint){t.String("id").Length(64).Unique();t.String("rule_id").Length(64);t.String("event_key").Length(64);t.String("scope").Length(64);t.String("state").Length(24);t.Timestamp("created_at");t.Index("created_at");t.Index("scope")})
}
