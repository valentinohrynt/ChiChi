package migrations

import (
	"context"

	"go.laravel.com/schema"
)

// createAcceptanceBudget adds the isolated acceptance-run model-request
// budget ledger. It is inert unless CHICHI_ACCEPTANCE_BUDGET_ID is configured
// for the process.
func createAcceptanceBudget(ctx context.Context) error {
	if err := schema.Create(ctx, "chichi_acceptance_model_budgets", func(t *schema.Blueprint) {
		t.String("budget_id").Length(96).Unique()
		t.Integer("max_requests")
		t.Integer("reserved_requests").Default(0)
		t.Timestamps()
	}); err != nil {
		return err
	}
	return schema.Create(ctx, "chichi_acceptance_model_requests", func(t *schema.Blueprint) {
		t.ID()
		t.String("budget_id").Length(96)
		t.Integer("sequence")
		t.String("process_id").Length(160)
		t.String("provider").Length(32)
		t.String("requested_model").Length(191)
		t.String("endpoint_class").Length(64)
		t.Boolean("is_retry").Default(false)
		t.Boolean("is_fallback").Default(false)
		t.Timestamp("reserved_at")
		t.String("result_class").Length(32).Default("reserved")
		t.Integer("http_status").Nullable()
		t.Boolean("timed_out").Default(false)
		t.Timestamp("completed_at").Nullable()
		t.Unique("budget_id", "sequence")
		t.Index("budget_id", "reserved_at")
	})
}
