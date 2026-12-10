package migrations
import("context";"go.laravel.com/schema")
func addSourceImages(ctx context.Context)error{return schema.Alter(ctx,"chichi_offerings",func(t *schema.Blueprint){t.Text("image_ref").Nullable()})}
