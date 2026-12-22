package migrations_test

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"app/database/migrations"

	"go.laravel.com/db"
	"go.laravel.com/db/mysql"
	"go.laravel.com/db/postgres"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/schema"
)

func migrationDrivers() []db.Driver {
	return []db.Driver{sqlite.Driver, mysql.Driver, postgres.Driver}
}

func createUpgradeDatabase(t *testing.T) (string, func()) {
	t.Helper()
	base := strings.TrimSpace(os.Getenv("CHICHI_TEST_DATABASE_URL"))
	if base == "" {
		t.Chdir(t.TempDir())
		return "sqlite:upgrade.sqlite", func() {}
	}
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("chichi_upgrade_%d", time.Now().UnixNano())
	temp := *u
	temp.Path = "/" + name
	dsn := temp.String()
	if err := db.CreateDatabase(context.Background(), db.Config{URL: dsn}, migrationDrivers()...); err != nil {
		t.Fatalf("create upgrade database: %v", err)
	}
	return dsn, func() {
		admin := *u
		switch strings.ToLower(u.Scheme) {
		case "postgres", "postgresql":
			admin.Path = "/postgres"
		default:
			admin.Path = "/"
		}
		conn, err := db.Open(db.Config{URL: admin.String()}, migrationDrivers()...)
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = db.Exec(conn.Context(context.Background()), "drop database if exists "+name)
	}
}

func TestMigrationsFreshAndUpgradePreserveLegacyData(t *testing.T) {
	dsn, drop := createUpgradeDatabase(t)
	t.Cleanup(drop)
	conn, err := db.Open(db.Config{URL: dsn}, migrationDrivers()...)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ctx := conn.Context(context.Background())

	baseline := []db.Migration{}
	pending := []db.Migration{}
	for _, migration := range migrations.All {
		if strings.HasPrefix(migration.Name, "2026_12_17_") {
			pending = append(pending, migration)
		} else {
			baseline = append(baseline, migration)
		}
	}
	if len(baseline) == 0 || len(pending) == 0 {
		t.Fatalf("unexpected migration partition: baseline=%d pending=%d", len(baseline), len(pending))
	}
	if applied, err := (db.Migrator{DB: conn, Migrations: baseline}).Migrate(ctx); err != nil || applied != len(baseline) {
		t.Fatalf("baseline migrations: applied=%d err=%v", applied, err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	if _, err := db.Exec(ctx, "insert into chichi_offerings (sku,kind,name,category,description,price_minor,currency,stock,published,created_at,updated_at) values (?,?,?,?,?,?,?,?,?,?,?)",
		"LEGACY-1", "product", "Legacy Product", "legacy", "legacy data", 1500, "IDR", 7, true, now, now); err != nil {
		t.Fatalf("insert legacy offering: %v", err)
	}
	if _, err := db.Exec(ctx, "insert into chichi_messages (event_key,scope,gateway_id,route_hash,payload,status,created_at,updated_at) values (?,?,?,?,?,?,?,?)",
		"legacy-event-1", strings.Repeat("a", 64), "gowa", "route", "cipher", "pending", now, now); err != nil {
		t.Fatalf("insert legacy message: %v", err)
	}
	if _, err := db.Exec(ctx, "insert into chichi_knowledge (slug,title,body,published,created_at,updated_at) values (?,?,?,?,?,?)",
		"legacy-faq", "Legacy FAQ", "legacy body", true, now, now); err != nil {
		t.Fatalf("insert legacy knowledge: %v", err)
	}

	// Upgrade in two additive batches, as happens across releases.
	half := len(pending) / 2
	if applied, err := (db.Migrator{DB: conn, Migrations: pending[:half]}).Migrate(ctx); err != nil || applied != half {
		t.Fatalf("first upgrade batch: applied=%d err=%v", applied, err)
	}
	if applied, err := (db.Migrator{DB: conn, Migrations: pending[half:]}).Migrate(ctx); err != nil || applied != len(pending)-half {
		t.Fatalf("second upgrade batch: applied=%d err=%v", applied, err)
	}
	if applied, err := (db.Migrator{DB: conn, Migrations: migrations.All}).Migrate(ctx); err != nil || applied != 0 {
		t.Fatalf("migration replay not idempotent: applied=%d err=%v", applied, err)
	}

	// Existing rows and columns survive; altered offerings gain new nullable fields.
	row, err := db.SelectOne[struct {
		SKU      string  `db:"sku"`
		Name     string  `db:"name"`
		Stock    *int    `db:"stock"`
		ImageSHA *string `db:"image_sha256"`
	}](ctx, "select sku,name,stock,image_sha256 from chichi_offerings where sku=?", "LEGACY-1")
	if err != nil || row.SKU != "LEGACY-1" || row.Name != "Legacy Product" || row.Stock == nil || *row.Stock != 7 || row.ImageSHA != nil {
		t.Fatalf("legacy offering not preserved: %v %#v", err, row)
	}
	if count, err := db.SelectOne[int64](ctx, "select count(*) from chichi_messages where event_key=?", "legacy-event-1"); err != nil || count != 1 {
		t.Fatalf("legacy message not preserved: %v %d", err, count)
	}
	if count, err := db.SelectOne[int64](ctx, "select count(*) from chichi_knowledge where slug=?", "legacy-faq"); err != nil || count != 1 {
		t.Fatalf("legacy knowledge not preserved: %v %d", err, count)
	}
	for _, table := range []string{
		"chichi_provider_configs", "chichi_model_routes", "chichi_adk_sessions",
		"chichi_workflows", "chichi_workflow_versions", "chichi_workflow_runs", "chichi_workflow_checkpoints", "chichi_workflow_events", "chichi_workflow_approvals",
		"chichi_embedding_cache", "chichi_local_vectors",
		"chichi_crm_field_definitions", "chichi_crm_field_values", "chichi_crm_scoring_rules", "chichi_lead_scores", "chichi_crm_segments", "chichi_crm_pipelines",
		"chichi_execution_traces", "chichi_audit_events",
		"chichi_evaluation_datasets", "chichi_evaluation_runs", "chichi_quality_reviews",
		"chichi_webchat_sessions", "chichi_webchat_messages", "chichi_mcp_server_tokens",
		"chichi_payment_links", "chichi_payment_events", "chichi_refund_records",
		"chichi_rag_documents", "chichi_rag_chunks", "chichi_website_sources", "chichi_website_pages",
		"chichi_crm_summaries", "chichi_crm_preferences", "chichi_booking_providers", "chichi_bookings", "chichi_plugin_installations",
		"chichi_acceptance_model_budgets", "chichi_acceptance_model_requests",
	} {
		exists, err := schema.HasTable(ctx, table)
		if err != nil || !exists {
			t.Fatalf("new table %s missing after upgrade: %v", table, err)
		}
	}
	for _, column := range []string{"image_sha256", "normalized_sha256", "phash", "dhash"} {
		exists, err := schema.HasColumn(ctx, "chichi_offerings", column)
		if err != nil || !exists {
			t.Fatalf("new offering column %s missing after upgrade: %v", column, err)
		}
	}
}
