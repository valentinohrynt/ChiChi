package feature_test

import (
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"app/services"
	"app/services/agent"
	"app/services/agent/providers"
	"app/tests"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
)

func TestADKOnlyRuntimeArchitectureAndConfigurationNormalization(t *testing.T) {
	for _, key := range []string{"CHICHI_ADK_ENABLED", "CHICHI_ADK_DEFAULT_RUNTIME"} {
		if services.IsFeatureFlag(key) {
			t.Fatalf("obsolete ADK runtime toggle %s is still a feature flag", key)
		}
	}
	for _, def := range services.FeatureFlagDefs {
		if strings.Contains(def.Key, "ADK") {
			t.Fatalf("ADK runtime must not be an optional feature flag: %#v", def)
		}
	}

	client := tests.New(t, laraveltest.Env(map[string]string{
		"CHICHI_ADK_ENABLED":              "false",
		"CHICHI_ADK_DEFAULT_RUNTIME":      "false",
		"CHICHI_UNIFIED_PROVIDER_ENABLED": "true",
	}))
	ctx := client.Context()
	var hits atomic.Int64
	server := toolReplyServer(t, "adk-only reply", &hits, "adk-only-secret")
	defer server.Close()
	saveProviderFixture(t, ctx, "adk-only-provider", server.URL, "adk-only-secret", "test-model")
	if err := agent.ValidateStudioIntegrations(ctx, agent.StudioConfig{}, "default"); err != nil {
		t.Fatal(err)
	}

	// Legacy encrypted configuration with native/adk runtime selections remains
	// readable, preserves credentials and normalizes to the sole ADK runtime.
	legacy := agent.StudioConfig{
		Default:        "support",
		DefaultRuntime: "native",
		Agents: []agent.Profile{
			{ID: "support", Name: "Support", ProviderID: "adk-only-provider", Runtime: "native", Instructions: "keep this instruction"},
			{ID: "legacy-key", Name: "Legacy Key", Provider: "openrouter", Model: "vendor/model", Key: "agent-secret"},
		},
	}
	raw, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := crypt.EncryptString(ctx, string(raw))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "insert into chichi_settings (name,ciphertext,revision,created_at,updated_at) values (?,?,?,?,?)",
		"agent_studio", sealed, "legacy-rev", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	loaded, rev, err := agent.LoadStudio(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if rev != "legacy-rev" || loaded.DefaultRuntime != "" || loaded.Agents[0].Runtime != "" ||
		loaded.Agents[0].Instructions != "keep this instruction" || loaded.Agents[1].Key != "agent-secret" {
		t.Fatalf("legacy configuration normalization lost data or runtime fields: %#v rev=%q", loaded, rev)
	}

	if err := services.SaveFeatures(ctx, map[string]bool{"CHICHI_ADK_ENABLED": true}, "env"); err == nil {
		t.Fatal("obsolete ADK feature flag was accepted by SaveFeatures")
	}
	if _, err := db.Exec(ctx, "insert into chichi_studio_revisions (revision,ciphertext,created_at) values (?,?,?)",
		"legacyrev1", sealed, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	rollback, err := agent.ReadStudioRevision(ctx, "legacyrev1")
	if err != nil || rollback.DefaultRuntime != "" || rollback.Agents[0].Runtime != "" {
		t.Fatalf("rollback snapshot runtime was not normalized: %v %#v", err, rollback)
	}

	// Direct execution with legacy runtime values always goes through ADK.
	outcome, err := agent.RunDetailed(ctx, agent.Config{}, "hello", nil, "", agent.RunOptions{
		Studio:    &agent.StudioRuntime{Config: legacy, Current: legacy.Agents[0]},
		Workspace: "default", SessionID: "legacy-session-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if outcome.Runtime != "google_adk" || outcome.Result.Metadata["adk_orchestrator"] != "google.golang.org/adk/runner" ||
		outcome.Output != "adk-only reply" || hits.Load() == 0 {
		t.Fatalf("legacy runtime did not execute through ADK: %#v hits=%d", outcome, hits.Load())
	}

	// The default legacy commerce assistant (no Agent Studio profile) also
	// executes through ADK using the default model route.
	if err := agent.ValidateStudioIntegrations(ctx, loaded, "default"); err != nil {
		t.Fatal(err)
	}
	if err := agent.SaveStudio(ctx, loaded, "legacy-rev"); err != nil {
		t.Fatal(err)
	}
	// SaveStudio persists normalized configuration without runtime selection.
	rows, err := db.Select[struct {
		Ciphertext string `db:"ciphertext"`
	}](ctx, "select ciphertext from chichi_settings where name=?", "agent_studio")
	if err != nil || len(rows) != 1 {
		t.Fatalf("saved studio row: %v %#v", err, rows)
	}
	savedRaw, err := crypt.DecryptString(ctx, rows[0].Ciphertext)
	if err != nil || strings.Contains(savedRaw, `"runtime"`) || strings.Contains(savedRaw, `"default_runtime"`) {
		t.Fatalf("runtime selection persisted after normalization: %v %s", err, savedRaw)
	}

	// Default legacy assistant with unified default route.
	if err := providers.SaveRoute(ctx, providers.Route{ID: "default", Workspace: "default", Primary: "adk-only-provider", MaxAttempts: 1}, ""); err != nil {
		t.Fatal(err)
	}
	defaultOutcome, err := agent.RunDetailed(ctx, agent.Config{}, "hello default", nil, "", agent.RunOptions{
		Workspace: "default", SessionID: "default-assistant-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if defaultOutcome.Runtime != "google_adk" ||
		defaultOutcome.Result.Metadata["adk_orchestrator"] != "google.golang.org/adk/runner" ||
		defaultOutcome.Output != "adk-only reply" {
		t.Fatalf("default commerce assistant did not execute through ADK: %#v", defaultOutcome)
	}

	// Unknown runtime values fail safely.
	unknown := agent.StudioConfig{Agents: []agent.Profile{{ID: "support", Name: "Support", Runtime: "other-engine"}}}
	if err := unknown.Validate(); err == nil {
		t.Fatal("unknown runtime value was accepted")
	}
	if _, err := agent.RunDetailed(ctx, agent.Config{}, "hello", nil, "", agent.RunOptions{
		Studio: &agent.StudioRuntime{Config: unknown, Current: unknown.Agents[0]}, Workspace: "default",
	}); err == nil {
		t.Fatal("unknown runtime executed")
	}
}
