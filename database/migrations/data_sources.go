package migrations
import("context";"go.laravel.com/schema")
func createDataSources(ctx context.Context)error{
 if e:=schema.Alter(ctx,"chichi_offerings",func(t *schema.Blueprint){t.String("source_id").Length(64).Nullable();t.Index("source_id")});e!=nil{return e}
 return schema.Create(ctx,"chichi_data_sources",func(t *schema.Blueprint){t.String("id").Length(64).Unique();t.Text("ciphertext");t.String("revision").Length(64);t.String("status").Length(24);t.Integer("items").Default(0);t.Timestamp("last_sync").Nullable();t.Timestamp("last_attempt").Nullable();t.Timestamps()})
}
