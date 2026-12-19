package bootstrap

import (
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/inertia"
	"app/database/migrations"
	"app/commands"
	"app/services/inbox"
 "app/services/social"
 "app/services/indexworker"
 "app/services/datasource"
	"app/models"
	"app/resources"
	"app/routes"
	"app/services"
)

func Options() laravel.Options {
	return laravel.Options{
		Routes: laravel.Routes{Web: routes.Web, API: routes.API, Bare: routes.Webhooks, Health: "/up"},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			m.Web.Append(auth.Session[models.User]{})
			m.Web.Append(inertia.Middleware{ErrorPage: "Error"})
		},
		Views: resources.Views,
		Drivers: []db.Driver{sqlite.Driver, mysql.Driver, postgres.Driver},
		Migrations: migrations.All,
        Jobs: []any{inbox.Process{},social.Execute{},indexworker.Run{},datasource.SyncJob{},datasource.ImageJob{}},
        Schedule: commands.Schedule,
        Commands: []laravel.Command{&commands.ImportCatalog{},&commands.VectorIndex{},&commands.CatalogImage{},&commands.Operator{},&commands.ImportLegacy{},&commands.RelocateDatabase{},&commands.StudioSmoke{},&commands.PlatformSmoke{},&commands.BackupCreate{},&commands.BackupRestore{}},
		Services: laravel.BuildServices(services.New),
	}
}
