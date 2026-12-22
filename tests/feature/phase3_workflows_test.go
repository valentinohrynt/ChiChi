package feature_test

import (
	"strings"
	"testing"

	"app/services/operators"
	"app/tests"
)

func TestTeamAndAutomationJSONWorkflows(t *testing.T) {
	client := tests.New(t, adminEnv(nil))
	ctx := client.Context()
	auth := client.WithoutRedirects().WithHeader("Authorization", adminBasic("admin", "0123456789abcdef"))

	res := auth.PostJSON("/admin/operators", map[string]any{
		"username": "staff1", "role": "support", "password": "staff-password-12345", "action": "save",
	})
	res.AssertStatus(302)
	if operators.Authenticate(ctx, "staff1", "staff-password-12345") != "support" {
		t.Fatal("employee account was not created from lowercase form payload")
	}
	res = auth.PostJSON("/admin/operators", map[string]any{
		"username": "staff1", "role": "support", "password": "", "action": "disable",
	})
	res.AssertStatus(302)
	if operators.Authenticate(ctx, "staff1", "staff-password-12345") != "" {
		t.Fatal("disabled employee can still authenticate")
	}

	res = auth.PostJSON("/admin/automation", map[string]any{
		"revision": "",
		"snapshot": `{"id":"rule_welcome","name":"Welcome label","enabled":true,"trigger":"incoming","gateway":"","media":"","stage":"","label":"","steps":[{"action":"add_label","value":"new"}]}`,
	})
	res.AssertStatus(302)
	if !strings.Contains(res.Header.Get("Location"), "result=saved") {
		t.Fatalf("automation save did not succeed: %q", res.Header.Get("Location"))
	}
	page := auth.Get("/admin/automation")
	page.AssertStatus(200)
	if !strings.Contains(page.Body, "Welcome label") {
		t.Fatal("saved automation is missing from the automation page")
	}

	bad := auth.WithHeader("X-Inertia", "true").PostJSON("/admin/automation", map[string]any{
		"revision": "",
		"snapshot": `{"id":"rule_bad","name":"Bad automation","enabled":true,"trigger":"incoming","gateway":"missing","media":"","stage":"","label":"","steps":[]}`,
	})
	bad.AssertStatus(302)
	location := bad.Header.Get("Location")
	if !strings.Contains(location, "result=failed") || !strings.Contains(location, "error=") {
		t.Fatalf("unexpected automation error redirect: %q", location)
	}
}
