package feature_test

import (
	"strings"
	"testing"

	"app/services"
	"app/services/agent"
	"app/services/observability"
	"app/services/operators"
	"app/tests"
)

func TestOnboardingFlowBusinessProfileAndChecklist(t *testing.T) {
	client := tests.New(t, adminEnv(nil))
	ctx := client.Context()
	auth := client.WithoutRedirects().WithHeader("Authorization", adminBasic("admin", "0123456789abcdef"))

	needed, err := services.IsNewInstallation(ctx)
	if err != nil || !needed {
		t.Fatalf("fresh installation should need onboarding: %v %v", needed, err)
	}
	auth.Get("/admin/onboarding").AssertStatus(200)
	needed, err = services.IsNewInstallation(ctx)
	if err != nil || needed {
		t.Fatalf("opening onboarding should record progress state: %v %v", needed, err)
	}

	auth.PostJSON("/admin/onboarding", map[string]any{
		"action": "profile", "name": "Toko Nusantara", "category": "Retail", "description": "Coffee and brewing tools", "language": "id", "timezone": "Asia/Jakarta",
	}).AssertStatus(302)
	profile, profileRev, err := services.LoadBusinessProfile(ctx)
	if err != nil || profile.Name != "Toko Nusantara" || profile.Language != "id" || profileRev == "env" {
		t.Fatalf("business profile: %v %#v rev=%q", err, profile, profileRev)
	}
	state, _, err := services.LoadOnboardingState(ctx)
	if err != nil || state.Step != 2 {
		t.Fatalf("onboarding progress: %v %#v", err, state)
	}

	ai, _, err := services.AIConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	auth.PostJSON("/admin/onboarding", map[string]any{
		"action": "ai", "provider": "openai", "model": "gpt-4o-mini", "key": "test-key", "revision": "env",
	}).AssertStatus(302)
	ai, _, err = services.AIConfig(ctx)
	if err != nil || ai.Provider != "openai" || ai.Model != "gpt-4o-mini" || ai.Key != "test-key" || ai.Business != "Toko Nusantara" {
		t.Fatalf("AI settings: %v %#v", err, ai)
	}
	studio, studioRev, err := agent.LoadStudio(ctx)
	if err != nil {
		t.Fatal(err)
	}
	auth.PostJSON("/admin/onboarding", map[string]any{
		"action": "assistant", "name": "Nusa Assistant", "personality": "friendly", "language": "id",
		"capabilities": []string{"answer_questions", "recommend_products", "escalate"}, "extra_instructions": "Mention free delivery over Rp250.000.", "revision": studioRev,
	}).AssertStatus(302)
	studio, _, err = agent.LoadStudio(ctx)
	if err != nil || studio.Default == "" {
		t.Fatalf("assistant not configured: %v %#v", err, studio)
	}
	saved, ok := studio.Find(studio.Default)
	if !ok || saved.Name != "Nusa Assistant" || !saved.Commerce || !saved.HumanHandoff || !strings.Contains(saved.Instructions, "free delivery") {
		t.Fatalf("saved assistant: %#v", saved)
	}
	checklist, _, err := services.LoadSetupChecklist(ctx)
	if err != nil || !checklist.BusinessProfile || !checklist.AIService || !checklist.Assistant || checklist.Onboarding {
		t.Fatalf("checklist before completion: %v %#v", err, checklist)
	}

	// Skipping an optional step records it as skipped, not completed.
	auth.PostJSON("/admin/onboarding", map[string]any{"action": "skip_step", "step": 3}).AssertStatus(302)
	state, _, err = services.LoadOnboardingState(ctx)
	if err != nil || !containsInt(state.SkippedSteps, 3) || containsInt(state.CompletedSteps, 3) || state.Step != 4 {
		t.Fatalf("skip step state: %v %#v", err, state)
	}
	auth.PostJSON("/admin/onboarding", map[string]any{"action": "save_progress", "step": 6, "completed_step": 6}).AssertStatus(302)
	state, _, err = services.LoadOnboardingState(ctx)
	if err != nil || !containsInt(state.CompletedSteps, 6) || state.Step != 6 {
		t.Fatalf("completed step state: %v %#v", err, state)
	}
	auth.PostJSON("/admin/onboarding", map[string]any{"action": "skip_step", "step": 6}).AssertStatus(302)
	state, _, err = services.LoadOnboardingState(ctx)
	if err != nil || !containsInt(state.SkippedSteps, 6) || containsInt(state.CompletedSteps, 6) || state.Step != 7 {
		t.Fatalf("skip completed step state: %v %#v", err, state)
	}
	auth.PostJSON("/admin/onboarding", map[string]any{"action": "complete"}).AssertStatus(302)
	state, _, err = services.LoadOnboardingState(ctx)
	if err != nil || !state.Completed || state.Skipped {
		t.Fatalf("onboarding completion: %v %#v", err, state)
	}
	audit, err := observability.ListAudit(ctx, observability.AuditFilter{Workspace: "default", Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, event := range audit {
		found[event.Action] = true
	}
	if !found["business_profile.update"] || !found["onboarding.assistant"] || !found["onboarding.complete"] {
		t.Fatalf("missing onboarding audits: %#v", found)
	}

	// Business profile HTTP endpoint uses optimistic revision locking.
	auth.PostJSON("/admin/business-profile", map[string]any{
		"name": "Toko Baru", "category": "Retail", "description": "", "language": "en", "timezone": "UTC", "revision": profileRev,
	}).AssertStatus(302)
	auth.PostJSON("/admin/business-profile", map[string]any{
		"name": "Stale", "category": "Retail", "description": "", "language": "en", "timezone": "UTC", "revision": profileRev,
	}).AssertStatus(422)
	updated, _, err := services.LoadBusinessProfile(ctx)
	if err != nil || updated.Name != "Toko Baru" {
		t.Fatalf("updated profile: %v %#v", err, updated)
	}
}

func TestOnboardingExistingInstallationAndRBAC(t *testing.T) {
	existing := tests.New(t, adminEnv(map[string]string{
		"AI_PROVIDER": "openai", "AI_API_KEY": "existing-key", "AI_MODEL": "gpt-4o-mini",
	}))
	needed, err := services.IsNewInstallation(existing.Context())
	if err != nil || needed {
		t.Fatalf("configured installation should not be treated as new: %v %v", needed, err)
	}

	client := tests.New(t, adminEnv(nil))
	ctx := client.Context()
	auth := client.WithoutRedirects().WithHeader("Authorization", adminBasic("admin", "0123456789abcdef"))
	auth.PostJSON("/admin/onboarding", map[string]any{"action": "skip"}).AssertStatus(302)
	state, _, err := services.LoadOnboardingState(ctx)
	if err != nil || !state.Skipped {
		t.Fatalf("skip state: %v %#v", err, state)
	}
	// Completing without an AI service or assistant is rejected.
	auth.PostJSON("/admin/onboarding", map[string]any{"action": "complete"}).AssertStatus(302)
	state, _, err = services.LoadOnboardingState(ctx)
	if err != nil || state.Completed {
		t.Fatalf("incomplete activation accepted: %v %#v", err, state)
	}

	if err := operators.Set(ctx, "support1", "support", "support-password-1234", false); err != nil {
		t.Fatal(err)
	}
	support := client.WithoutRedirects().WithHeader("Authorization", adminBasic("support1", "support-password-1234"))
	support.PostJSON("/admin/onboarding", map[string]any{"action": "save_progress", "step": 2}).AssertStatus(403)
	support.PostJSON("/admin/business-profile", map[string]any{"name": "Nope", "revision": "env"}).AssertStatus(403)
	support.PostJSON("/admin/channels/test", map[string]any{"id": "whatsapp"}).AssertStatus(403)
	client.WithoutRedirects().Get("/admin/onboarding").AssertStatus(401)
	client.WithoutRedirects().PostJSON("/admin/channels/test", map[string]any{"id": "whatsapp"}).AssertStatus(401)

	// Existing env defaults still count as configured installations for tests.
}

func TestOnboardingCompletionRequiresBusinessProfile(t *testing.T) {
	client := tests.New(t, adminEnv(nil))
	ctx := client.Context()
	auth := client.WithoutRedirects().WithHeader("Authorization", adminBasic("admin", "0123456789abcdef"))
	_, studioRev, err := agent.LoadStudio(ctx)
	if err != nil {
		t.Fatal(err)
	}
	auth.PostJSON("/admin/onboarding", map[string]any{
		"action": "ai", "provider": "openai", "model": "gpt-4o-mini", "key": "test-key", "revision": "env",
	}).AssertStatus(302)
	auth.PostJSON("/admin/onboarding", map[string]any{
		"action": "assistant", "name": "Assistant", "personality": "friendly", "language": "en",
		"capabilities": []string{"answer_questions"}, "revision": studioRev,
	}).AssertStatus(302)
	res := auth.PostJSON("/admin/onboarding", map[string]any{"action": "complete"})
	res.AssertStatus(302)
	if !strings.Contains(res.Header.Get("Location"), "step=7") || !strings.Contains(res.Header.Get("Location"), "error=") {
		t.Fatalf("expected missing business profile redirect: %q", res.Header.Get("Location"))
	}
	state, _, err := services.LoadOnboardingState(ctx)
	if err != nil || state.Completed {
		t.Fatalf("completion without business profile was accepted: %v %#v", err, state)
	}
}

func TestInertiaFriendlyErrorRedirectsPreserveAPIStatuses(t *testing.T) {
	client := tests.New(t, adminEnv(nil))
	auth := client.WithoutRedirects().WithHeader("Authorization", adminBasic("admin", "0123456789abcdef"))

	// A stale save keeps the existing 422 response for non-Inertia callers.
	auth.PostJSON("/admin/business-profile", map[string]any{
		"name": "Updated", "category": "", "description": "", "language": "en", "timezone": "UTC", "revision": "env",
	}).AssertStatus(302)
	auth.PostJSON("/admin/business-profile", map[string]any{
		"name": "Stale", "category": "", "description": "", "language": "en", "timezone": "UTC", "revision": "env",
	}).AssertStatus(422)

	// Inertia form submissions are redirected back with a friendly error instead of a raw 422 page.
	inertia := auth.WithHeader("X-Inertia", "true")
	res := inertia.PostJSON("/admin/business-profile", map[string]any{
		"name": "Stale", "category": "", "description": "", "language": "en", "timezone": "UTC", "revision": "env",
	})
	res.AssertStatus(302)
	location := res.Header.Get("Location")
	if !strings.Contains(location, "section=company") || !strings.Contains(location, "operation=failed") || !strings.Contains(location, "error=") {
		t.Fatalf("unexpected Inertia profile error redirect: %q", location)
	}

	// Catalog validation errors follow the same contract.
	auth.PostJSON("/admin/catalog?section=catalog", map[string]any{"snapshot": "not-json"}).AssertStatus(422)
	res = inertia.PostJSON("/admin/catalog?section=catalog", map[string]any{"snapshot": "not-json"})
	res.AssertStatus(302)
	location = res.Header.Get("Location")
	if !strings.Contains(location, "section=catalog") || !strings.Contains(location, "operation=failed") || !strings.Contains(location, "error=") {
		t.Fatalf("unexpected Inertia catalog error redirect: %q", location)
	}
}

func containsInt(list []int, value int) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}
