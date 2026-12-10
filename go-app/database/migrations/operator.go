package migrations
import("context";"go.laravel.com/schema")
func createOperatorSettings(ctx context.Context)error{
 return schema.Create(ctx,"chichi_settings",func(t *schema.Blueprint){
  t.String("name").Length(64).Unique();t.Text("ciphertext");t.String("revision").Length(64);t.Timestamps()
 })
}
