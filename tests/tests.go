package tests

import (
	"os"
	"testing"

	"go.laravel.com/laraveltest"

	"app/bootstrap"
)

// New builds an isolated application with a fresh migrated test database.
// Tests must use client.Context() when calling services directly.
func New(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()
	databaseURL := os.Getenv("CHICHI_TEST_DATABASE_URL")
	if databaseURL == "" {
		databaseURL = "sqlite::memory:"
	}
	options := []laraveltest.Option{
		laraveltest.Env(map[string]string{
			"APP_ENV":                   "testing",
			"APP_DEBUG":                 "true",
			"BCRYPT_ROUNDS":             "4",
			"BROADCAST_CONNECTION":      "discard",
			"CACHE_STORE":               "memory",
			"CHICHI_AUTO_REPLY_ENABLED": "",
			"CHICHI_INBOUND_ENABLED":    "",
			"DATABASE_URL":              databaseURL,
			"FEATURE_STORE":             "memory",
			"INERTIA_SSR":               "false",
			"MAIL_MAILER":               "log",
			"OTEL_SDK_DISABLED":         "true",
			"QUEUE_CONNECTION":          "sync",
			"SESSION_DRIVER":            "memory",
			"SMS_SENDER":                "log",
			"WORKFLOW_STORE":            "memory",
		}),
		laraveltest.RefreshDatabase,
	}
	options = append(options, with...)
	return laraveltest.New(t, bootstrap.Options(), options...)
}
