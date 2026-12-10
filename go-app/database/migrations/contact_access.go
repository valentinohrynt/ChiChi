package migrations
import("context";"go.laravel.com/schema")
func createContactAccess(ctx context.Context)error{
 if e:=schema.Create(ctx,"chichi_teams",func(t *schema.Blueprint){t.String("id").Length(64).Unique();t.String("name").Length(100);t.String("revision").Length(64);t.Timestamps()});e!=nil{return e}
 if e:=schema.Create(ctx,"chichi_team_members",func(t *schema.Blueprint){t.String("id").Length(64).Unique();t.String("team_id").Length(64);t.String("username").Length(64);t.Index("username","team_id");t.Index("team_id")});e!=nil{return e}
 return schema.Create(ctx,"chichi_contact_teams",func(t *schema.Blueprint){t.String("scope").Length(64).Unique();t.String("team_id").Length(64);t.Index("team_id")})
}
