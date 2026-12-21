package feature_test

import (
	"errors"
	"strings"
	"testing"

	"app/services"
	"app/services/observability"
	"app/services/operators"
	"app/services/runtimeoptions"
	"app/tests"

	"go.laravel.com/db"
)

func TestFeatureFlagsDashboardOverrideLifecycle(t *testing.T) {
	client := tests.New(t, adminEnv(nil))
	ctx := client.Context()
	auth := client.WithoutRedirects().WithHeader("Authorization", adminBasic("admin", "0123456789abcdef"))

	before := auth.Get("/admin/evaluations")
	before.AssertStatus(200)
	if !strings.Contains(before.Body, `"enabled":false`) {
		t.Fatalf("evaluation page should start disabled: %s", before.Body)
	}
	if services.From(ctx).Features.EvaluationEnabled {
		t.Fatal("evaluation flag should default off")
	}

	res := auth.PostJSON("/admin/features", map[string]any{
		"revision": "env",
		"flags":    map[string]bool{"CHICHI_EVALUATION_ENABLED": true},
	})
	res.AssertStatus(302)

	state, err := services.LoadFeatureState(ctx)
	if err != nil || !state.Flags.EvaluationEnabled || !state.Overrides["CHICHI_EVALUATION_ENABLED"] || state.Revision == "env" {
		t.Fatalf("saved feature state: %v %#v", err, state)
	}
	if !services.From(ctx).Features.EvaluationEnabled || runtimeoptions.Get("CHICHI_EVALUATION_ENABLED") != "true" {
		t.Fatal("dashboard override did not take effect immediately")
	}
	cipher, err := db.SelectOne[string](ctx, "select ciphertext from chichi_settings where name=?", "features")
	if err != nil || strings.Contains(cipher, "CHICHI_EVALUATION_ENABLED") {
		t.Fatalf("feature overrides stored in plaintext: %v %q", err, cipher)
	}
	after := auth.Get("/admin/evaluations")
	after.AssertStatus(200)
	if !strings.Contains(after.Body, `"enabled":true`) {
		t.Fatalf("evaluation page should now be enabled: %s", after.Body)
	}

	audit, err := observability.ListAudit(ctx, observability.AuditFilter{Workspace: "default", Action: "feature_flag.update", Limit: 10})
	if err != nil || len(audit) != 1 || audit[0].ResourceID != "CHICHI_EVALUATION_ENABLED" || audit[0].Actor != "admin" {
		t.Fatalf("feature flag audit: %v %#v", err, audit)
	}

	if err := services.SaveFeatures(ctx, map[string]bool{"CHICHI_EVALUATION_ENABLED": false}, "env"); !errors.Is(err, services.ErrFeatureFlagsRevision) {
		t.Fatalf("stale revision error: %v", err)
	}
	err = services.SaveFeatures(ctx, map[string]bool{"CHICHI_WORKFLOW_DURABLE_ENABLED": true}, state.Revision)
	var dependency *services.FeatureDependencyError
	if !errors.As(err, &dependency) || dependency.Requires != "CHICHI_WORKFLOW_STUDIO_ENABLED" {
		t.Fatalf("dependency error: %v", err)
	}
	if err := services.SaveFeatures(ctx, map[string]bool{"CHICHI_NOPE": true}, state.Revision); err == nil {
		t.Fatal("unknown feature flag accepted")
	}

	// Returning to the env default removes the encrypted override row.
	if err := services.SaveFeatures(ctx, map[string]bool{"CHICHI_EVALUATION_ENABLED": false}, state.Revision); err != nil {
		t.Fatal(err)
	}
	count, err := db.SelectOne[int64](ctx, "select count(*) from chichi_settings where name=?", "features")
	if err != nil || count != 0 {
		t.Fatalf("feature override row not removed: %v %d", err, count)
	}
	if services.From(ctx).Features.EvaluationEnabled {
		t.Fatal("feature flag did not return to env default")
	}
}

func TestFeatureFlagsCanDisableEnvDefaultAndRespectLockAndRBAC(t *testing.T) {
	client := tests.New(t, adminEnv(map[string]string{"CHICHI_EVALUATION_ENABLED": "true"}))
	ctx := client.Context()
	if !services.From(ctx).Features.EvaluationEnabled {
		t.Fatal("env default flag should be enabled")
	}
	if err := services.SaveFeatures(ctx, map[string]bool{"CHICHI_EVALUATION_ENABLED": false}, "env"); err != nil {
		t.Fatal(err)
	}
	if services.From(ctx).Features.EvaluationEnabled || runtimeoptions.Get("CHICHI_EVALUATION_ENABLED") != "false" {
		t.Fatal("dashboard override did not disable env default flag")
	}

	locked := tests.New(t, adminEnv(map[string]string{
		"CHICHI_FEATURE_FLAGS_LOCKED": "true",
		"CHICHI_EVALUATION_ENABLED":   "true",
	}))
	lockedCtx := locked.Context()
	if !services.From(lockedCtx).Features.EvaluationEnabled {
		t.Fatal("locked env default should remain enabled")
	}
	if err := services.SaveFeatures(lockedCtx, map[string]bool{"CHICHI_EVALUATION_ENABLED": false}, "env"); !errors.Is(err, services.ErrFeatureFlagsLocked) {
		t.Fatalf("locked save error: %v", err)
	}
	lockedAuth := locked.WithoutRedirects().WithHeader("Authorization", adminBasic("admin", "0123456789abcdef"))
	lockedAuth.PostJSON("/admin/features", map[string]any{
		"revision": "env",
		"flags":    map[string]bool{"CHICHI_EVALUATION_ENABLED": false},
	}).AssertStatus(302)
	if !services.From(lockedCtx).Features.EvaluationEnabled {
		t.Fatal("locked feature flag changed through dashboard")
	}

	if err := operators.Set(ctx, "support1", "support", "support-password-1234", false); err != nil {
		t.Fatal(err)
	}
	support := client.WithoutRedirects().WithHeader("Authorization", adminBasic("support1", "support-password-1234"))
	support.PostJSON("/admin/features", map[string]any{
		"revision": "env",
		"flags":    map[string]bool{"CHICHI_EVALUATION_ENABLED": true},
	}).AssertStatus(403)
	client.WithoutRedirects().PostJSON("/admin/features", map[string]any{
		"revision": "env",
		"flags":    map[string]bool{"CHICHI_EVALUATION_ENABLED": true},
	}).AssertStatus(401)
}
