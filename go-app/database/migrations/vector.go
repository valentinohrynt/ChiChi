package migrations
import("context";"go.laravel.com/schema")
func createVectors(ctx context.Context)error{
 if e:=schema.Alter(ctx,"chichi_offerings",func(t *schema.Blueprint){t.String("image_hash").Length(64).Nullable()});e!=nil{return e}
 return schema.Create(ctx,"chichi_vectors",func(t *schema.Blueprint){t.BigInteger("offering_id").Unique();t.String("fingerprint").Length(64);t.String("version").Length(64);t.Timestamp("updated_at")})
}
