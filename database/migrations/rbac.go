package migrations
import("context";"go.laravel.com/schema")
func createOperators(ctx context.Context)error{return schema.Create(ctx,"chichi_operators",func(t *schema.Blueprint){t.String("username").Length(64).Unique();t.String("role").Length(20);t.String("password_hash").Length(255);t.Boolean("enabled").Default(true);t.Timestamps()})}
