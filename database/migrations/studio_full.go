package migrations
import("context";"go.laravel.com/schema")
func createStudioFull(ctx context.Context)error{
 if e:=schema.Create(ctx,"chichi_studio_revisions",func(t *schema.Blueprint){t.String("revision").Length(64).Unique();t.Text("ciphertext");t.Timestamp("created_at")});e!=nil{return e}
 if e:=schema.Create(ctx,"chichi_document_parts",func(t *schema.Blueprint){t.String("document_id").Length(64);t.Integer("ordinal");t.Text("ciphertext");t.Index("document_id","ordinal")});e!=nil{return e}
 return schema.Create(ctx,"chichi_document_vectors",func(t *schema.Blueprint){t.String("document_id").Length(64);t.Integer("ordinal");t.String("version").Length(64);t.Text("ciphertext");t.Index("document_id","version")})
}
