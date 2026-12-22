package bootstrap

import (
	"log/slog"

	"app/commands"
	"app/database/migrations"
	"app/models"
	"app/resources"
	"app/routes"
	"app/services"
	"app/services/datasource"
	"app/services/inbox"
	"app/services/indexworker"
	"app/services/requestlog"
	"app/services/social"
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/inertia"
	"go.laravel.com/middleware"
)

func Options() laravel.Options {
	var trustedProxies, trustedHosts []string
	return laravel.Options{
		Configure: func(_ *config.Config, env *config.Env) {
			trustedProxies = env.List("TRUSTED_PROXIES")
			trustedHosts = env.List("TRUSTED_HOSTS")
		},
		Routes: laravel.Routes{Web: routes.Web, API: routes.API, Bare: routes.Webhooks, Health: "/up"},
		LogHandler: func(next slog.Handler, env *config.Env) (slog.Handler, error) {
			return slog.New(next).With("service", "chichi", "environment", env.String("APP_ENV", "production")).Handler(), nil
		},
		Middleware: func(m *laravel.Middleware, cfg *config.Config) {
			m.Web.Append(auth.Session[models.User]{})
			m.Web.Append(inertia.Middleware{ErrorPage: "Error"})
			if len(trustedProxies) > 0 {
				m.Proxies = append([]string(nil), trustedProxies...)
			}
			if len(trustedHosts) > 0 {
				m.Replace(middleware.TrustHosts{Hosts: trustedHosts})
			}
			m.Global.Append(requestlog.Middleware{})
		},
		Views:      resources.Views,
		Drivers:    []db.Driver{sqlite.Driver, mysql.Driver, postgres.Driver},
		Migrations: migrations.All,
		Jobs:       []any{inbox.Process{}, social.Execute{}, indexworker.Run{}, datasource.SyncJob{}, datasource.ImageJob{}},
		Schedule:   commands.Schedule,
		Commands:   []laravel.Command{&commands.ImportCatalog{}, &commands.VectorIndex{}, &commands.CatalogImage{}, &commands.Operator{}, &commands.ImportLegacy{}, &commands.RelocateDatabase{}, &commands.StudioSmoke{}, &commands.PlatformSmoke{}, &commands.BackupCreate{}, &commands.BackupRestore{}, &commands.ConfigCheck{}},
		Services:   laravel.BuildServices(services.New),
	}
}
