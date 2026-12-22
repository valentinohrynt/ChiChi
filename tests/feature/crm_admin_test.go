package feature_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"app/services/agent/providers"
	"app/services/crm"
	"app/services/operators"
	"app/tests"
)

func TestCRMAdvancedAdminHTTPAuthorizationAndActions(t *testing.T) {
	disabled := tests.New(t, adminEnv(nil))
	disabled.WithHeader("Authorization", adminBasic("admin", "0123456789abcdef")).PostJSON("/admin/crm/advanced", map[string]any{"action": "field_save", "id": "budget"}).AssertStatus(404)
	disabled.WithHeader("Authorization", adminBasic("admin", "0123456789abcdef")).PostJSON("/admin/crm/copilot", map[string]any{"scope": strings.Repeat("a", 64)}).AssertStatus(404)

	client := tests.New(t, adminEnv(map[string]string{
		"CHICHI_ADVANCED_CRM_ENABLED":     "true",
		"CHICHI_AI_COPILOT_ENABLED":       "true",
		"CHICHI_UNIFIED_PROVIDER_ENABLED": "true",
	}))
	ctx := client.Context()
	auth := client.WithHeader("Authorization", adminBasic("admin", "0123456789abcdef"))
	scope := strings.Repeat("a", 64)
	if err := crm.Ensure(ctx, scope, "webchat"); err != nil {
		t.Fatal(err)
	}
	messageID := insertConversationMessage(t, ctx, scope, 1, "I need pricing for 10 units. Can you help?", "We will confirm pricing shortly.", "sent")
	// Admin can define typed fields.
	auth.PostJSON("/admin/crm/advanced", map[string]any{"action": "field_save", "id": "budget", "name": "Budget", "field_type": "number", "required": true}).AssertStatus(200)
	// Support operators can write contact values but cannot change schema configuration.
	if err := operators.Set(ctx, "support-user", "support", "supportpass123456", false); err != nil {
		t.Fatal(err)
	}
	support := client.WithHeader("Authorization", adminBasic("support-user", "supportpass123456"))
	support.PostJSON("/admin/crm/advanced", map[string]any{"action": "field_save", "id": "other", "name": "Other", "field_type": "text"}).AssertStatus(403)
	support.PostJSON("/admin/crm/advanced", map[string]any{"action": "field_value", "scope": scope, "field_id": "budget", "value": 2500}).AssertStatus(200)
	// Admin configures scoring, segment and pipeline.
	auth.PostJSON("/admin/crm/advanced", map[string]any{
		"action": "rule_save", "id": "budget-rule",
		"snapshot": `{"id":"budget-rule","name":"Budget","enabled":true,"conditions":[{"field":"fields.budget","operator":"gte","value":2000,"points":60}]}`,
	}).AssertStatus(200)
	res := auth.PostJSON("/admin/crm/advanced", map[string]any{"action": "score_recalculate", "scope": scope})
	res.AssertStatus(200)
	if !strings.Contains(res.Body, `"score":60`) {
		t.Fatalf("recalculate response: %s", res.Body)
	}
	auth.PostJSON("/admin/crm/advanced", map[string]any{
		"action": "score_override", "scope": scope, "score": 75, "reason": "Verified by phone", "confirmation": "OVERRIDE",
	}).AssertStatus(200)
	auth.PostJSON("/admin/crm/advanced", map[string]any{
		"action": "segment_save", "id": "high-intent",
		"snapshot": `{"id":"high-intent","name":"High intent","filter":{"stages":["new"],"min_score":60}}`,
	}).AssertStatus(200)
	res = auth.PostJSON("/admin/crm/advanced", map[string]any{"action": "segment_evaluate", "id": "high-intent"})
	res.AssertStatus(200)
	if !strings.Contains(res.Body, `"count":1`) {
		t.Fatalf("segment evaluation response: %s", res.Body)
	}
	auth.PostJSON("/admin/crm/advanced", map[string]any{
		"action": "pipeline_save", "id": "sales",
		"snapshot": `{"id":"sales","name":"Sales","stages":[{"id":"new","name":"New","order":1,"allowed_transitions":["qualified"]},{"id":"qualified","name":"Qualified","order":2,"required_fields":["budget","channel_confirm"],"allowed_transitions":["won"]},{"id":"won","name":"Won","order":3}]}`,
	}).AssertStatus(200)
	contact, _ := crm.Get(ctx, scope)
	if err := crm.Update(ctx, contact, contact.Profile, "new", ""); err != nil {
		t.Fatal(err)
	}
	auth.PostJSON("/admin/crm/advanced", map[string]any{"action": "transition", "scope": scope, "pipeline_id": "sales", "target_stage": "qualified"}).AssertStatus(422)
	auth.PostJSON("/admin/crm/advanced", map[string]any{"action": "field_save", "id": "channel_confirm", "name": "Channel confirmed", "field_type": "text"}).AssertStatus(200)
	support.PostJSON("/admin/crm/advanced", map[string]any{"action": "field_value", "scope": scope, "field_id": "channel_confirm", "value": "confirmed"}).AssertStatus(200)
	auth.PostJSON("/admin/crm/advanced", map[string]any{"action": "transition", "scope": scope, "pipeline_id": "sales", "target_stage": "qualified"}).AssertStatus(200)
	// Summary and consent-gated preference actions.
	res = auth.PostJSON("/admin/crm/advanced", map[string]any{"action": "summary_refresh", "scope": scope})
	res.AssertStatus(200)
	if !strings.Contains(res.Body, `"summary"`) {
		t.Fatalf("summary response: %s", res.Body)
	}
	auth.PostJSON("/admin/crm/advanced", map[string]any{"action": "preference_save", "scope": scope, "preference_name": "Language", "preference_value": "Indonesian", "consent": false}).AssertStatus(422)
	res = auth.PostJSON("/admin/crm/advanced", map[string]any{
		"action": "preference_save", "scope": scope, "preference_name": "Language",
		"preference_value": "Indonesian", "consent": true, "source_message_id": messageID,
	}).AssertStatus(200)
	if !strings.Contains(res.Body, `"preference"`) {
		t.Fatalf("preference response: %s", res.Body)
	}

	// Copilot generates a draft only; it never sends or mutates contact data.
	insertOffering(t, ctx, "COPILOT-SKU", true)
	copilotServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		content, _ := json.Marshal(map[string]any{
			"draft": "Halo, terima kasih. Stok produk sedang kami cek.", "intent": "pricing_question",
			"suggested_actions": []string{"Confirm quantity", "Verify catalog price"}, "recommended_skus": []string{"COPILOT-SKU", "FAKE-SKU"},
		})
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model": "test-model",
			"choices": []any{map[string]any{
				"finish_reason": "stop",
				"message":       map[string]any{"role": "assistant", "content": string(content)},
			}},
			"usage": map[string]any{"prompt_tokens": 10, "completion_tokens": 20},
		})
	}))
	defer copilotServer.Close()
	saveProviderFixture(t, ctx, "copilot-http", copilotServer.URL, "secret", "test-model")
	if err := providers.SaveRoute(ctx, providers.Route{ID: "default", Workspace: "default", Primary: "copilot-http"}, ""); err != nil {
		t.Fatal(err)
	}
	res = auth.PostJSON("/admin/crm/copilot", map[string]any{"scope": scope})
	res.AssertStatus(200)
	if !strings.Contains(res.Body, "COPILOT-SKU") || strings.Contains(res.Body, "FAKE-SKU") || !strings.Contains(res.Body, "pricing_question") {
		t.Fatalf("copilot response: %s", res.Body)
	}
	after, _ := crm.Get(ctx, scope)
	if after.Profile.Name != contact.Profile.Name || after.Stage != "qualified" {
		t.Fatalf("copilot mutated contact: before=%#v after=%#v", contact, after)
	}
	// Unauthorized roles cannot call the advanced CRM endpoints.
	client.WithHeader("Authorization", adminBasic("support-user", "wrong-password-123")).PostJSON("/admin/crm/advanced", map[string]any{"action": "score_recalculate", "scope": scope}).AssertStatus(401)
}

func TestCRMSaveInertiaErrorRedirectPreservesValidationStatus(t *testing.T) {
	client := tests.New(t, adminEnv(nil))
	ctx := client.Context()
	scope := strings.Repeat("c", 64)
	if err := crm.Ensure(ctx, scope, "webchat"); err != nil {
		t.Fatal(err)
	}
	insertConversationMessage(t, ctx, scope, 1, "Hello", "Hi there", "sent")
	contact, err := crm.Get(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	auth := client.WithoutRedirects().WithHeader("Authorization", adminBasic("admin", "0123456789abcdef"))
	payload := map[string]any{
		"scope": scope, "revision": contact.Revision, "stage": "lead", "assignee": "",
		"profile": map[string]any{"name": "Budi", "notes": "Prefers WhatsApp", "labels": []string{"vip"}, "agent": ""},
	}
	auth.PostJSON("/admin/crm", payload).AssertStatus(302)
	// A stale save keeps the existing 422 response for non-Inertia callers.
	auth.PostJSON("/admin/crm", payload).AssertStatus(422)
	// Inertia form submissions redirect back with a friendly error instead of a raw 422 page.
	res := auth.WithHeader("X-Inertia", "true").PostJSON("/admin/crm", payload)
	res.AssertStatus(302)
	location := res.Header.Get("Location")
	if !strings.Contains(location, "/admin/crm?result=failed") || !strings.Contains(location, "error=") {
		t.Fatalf("unexpected Inertia CRM error redirect: %q", location)
	}
	page := auth.Get("/admin/crm?result=failed&error=Customer+record+changed")
	page.AssertStatus(200)
	if !strings.Contains(page.Body, `"error":"Customer record changed"`) {
		t.Fatal("CRM error query was not exposed to the page")
	}
}
