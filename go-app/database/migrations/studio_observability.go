package migrations
import("context";"go.laravel.com/schema")
func createStudioObservability(ctx context.Context)error{
 if e:=schema.Alter(ctx,"chichi_agent_documents",func(t *schema.Blueprint){t.Integer("chunk_count").Nullable()});e!=nil{return e}
 return schema.Alter(ctx,"chichi_messages",func(t *schema.Blueprint){t.Text("agent_trace").Nullable();t.String("studio_revision").Length(64).Nullable();t.String("agent_id").Length(64).Nullable()})
}
