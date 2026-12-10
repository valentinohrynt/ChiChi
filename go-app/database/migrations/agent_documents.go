package migrations
import("context";"go.laravel.com/schema")
func createAgentDocuments(ctx context.Context)error{
 return schema.Create(ctx,"chichi_agent_documents",func(t *schema.Blueprint){
  t.String("id").Length(64).Unique();t.String("title").Length(191);t.Text("ciphertext");t.Timestamps()
 })
}
