package feature_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"app/services/agent/providers"
	"app/services/crm"
	"app/tests"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
)

func insertConversationMessage(t *testing.T, ctx context.Context, scope string, index int, text, answer, status string) int64 {
	t.Helper()
	payload, _ := json.Marshal(map[string]any{"Text": text, "MediaKind": ""})
	sealedPayload, err := crypt.EncryptString(ctx, string(payload))
	if err != nil {
		t.Fatal(err)
	}
	var sealedAnswer any
	if answer != "" {
		sealed, err := crypt.EncryptString(ctx, answer)
		if err != nil {
			t.Fatal(err)
		}
		sealedAnswer = sealed
	}
	now := time.Now().UTC()
	eventKey := fmt.Sprintf("crm-test-%d-%d", now.UnixNano(), index)
	id, err := db.Table("chichi_messages").InsertGetID(ctx, db.Values{
		"event_key": eventKey, "scope": scope, "gateway_id": "webchat", "route_hash": "route",
		"payload": sealedPayload, "answer": sealedAnswer, "status": status,
		"created_at": now, "updated_at": now,
	})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestCRMIntelligenceFieldsScoringSegmentsPipelinesSummaryPreferencesTimeline(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"CHICHI_ADVANCED_CRM_ENABLED": "true"}))
	ctx := client.Context()
	scope := strings.Repeat("a", 64)
	if err := crm.Ensure(ctx, scope, "webchat"); err != nil {
		t.Fatal(err)
	}
	messageID := insertConversationMessage(t, ctx, scope, 1, "I need a refund. When will it arrive?", "We will follow up and confirm the refund.", "sent")
	contact, err := crm.Get(ctx, scope)
	if err != nil {
		t.Fatal(err)
	}
	if err := crm.Update(ctx, contact, crm.Profile{Name: "Test Buyer", Labels: []string{"vip"}}, "lead", ""); err != nil {
		t.Fatal(err)
	}
	// Typed custom fields.
	if _, err := crm.SaveFieldDefinition(ctx, crm.FieldDefinition{ID: "budget", Workspace: "default", Name: "Budget", Type: crm.FieldNumber, Required: true}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := crm.SaveFieldDefinition(ctx, crm.FieldDefinition{ID: "channel-pref", Workspace: "default", Name: "Channel Preference", Type: crm.FieldSingleSelect, Options: []string{"email", "whatsapp"}}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := crm.SetFieldValue(ctx, "default", scope, "budget", 150, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := crm.SetFieldValue(ctx, "default", scope, "channel-pref", "email", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := crm.SetFieldValue(ctx, "default", scope, "channel-pref", "sms", ""); err == nil {
		t.Fatal("invalid select option accepted")
	}
	// Rule-based scoring and audited manual override.
	rule := crm.ScoringRule{ID: "hot-lead", Workspace: "default", Name: "Hot lead", Enabled: true, Conditions: []crm.ScoringCondition{
		{Field: "stage", Operator: "equals", Value: "lead", Points: 20},
		{Field: "budget", Operator: "gte", Value: 100, Points: 30},
	}}
	if _, err := crm.SaveScoringRule(ctx, rule, ""); err != nil {
		t.Fatal(err)
	}
	score, err := crm.RecalculateLeadScore(ctx, "default", scope, "operator")
	if err != nil || score.Score != 50 || len(score.Contributions) != 2 {
		t.Fatalf("recalculated score: %v %#v", err, score)
	}
	if err := crm.OverrideLeadScore(ctx, "default", scope, 80, "admin", "Verified buying intent"); err != nil {
		t.Fatal(err)
	}
	latest, err := crm.LatestLeadScore(ctx, "default", scope)
	if err != nil || latest == nil || latest.Score != 80 || latest.Source != "manual" || latest.Actor != "admin" {
		t.Fatalf("latest score: %v %#v", err, latest)
	}
	history, err := crm.LeadScoreHistory(ctx, "default", scope)
	if err != nil || len(history) != 2 {
		t.Fatalf("score history: %v %#v", err, history)
	}
	// Saved typed segment evaluation.
	segment := crm.Segment{ID: "hot-leads", Workspace: "default", Name: "Hot leads", Filter: crm.SegmentFilter{Stages: []string{"lead"}, MinScore: func() *int { v := 60; return &v }()}}
	if _, err := crm.SaveSegment(ctx, segment, ""); err != nil {
		t.Fatal(err)
	}
	matches, err := crm.EvaluateSegment(ctx, "default", segment, 20)
	if err != nil || len(matches) != 1 || matches[0] != scope {
		t.Fatalf("segment matches: %v %#v", err, matches)
	}
	// Configurable pipeline transition validation and required fields.
	pipeline := crm.PipelineDefinition{ID: "sales", Workspace: "default", Name: "Sales", Stages: []crm.PipelineStage{
		{ID: "new", Name: "New", Order: 1, AllowedTransitions: []string{"qualified"}},
		{ID: "qualified", Name: "Qualified", Order: 2, RequiredFields: []string{"budget"}, AllowedTransitions: []string{"won"}},
		{ID: "won", Name: "Won", Order: 3, RequiredFields: []string{"approval_code"}},
	}}
	if _, err := crm.SavePipeline(ctx, pipeline, ""); err != nil {
		t.Fatal(err)
	}
	if pipelines, err := crm.ListPipelines(ctx, "default"); err != nil || len(pipelines) != 1 {
		t.Fatalf("list pipelines: %v %#v", err, pipelines)
	}
	contact, _ = crm.Get(ctx, scope)
	if err := crm.Update(ctx, contact, contact.Profile, "new", ""); err != nil {
		t.Fatal(err)
	}
	if err := crm.TransitionContactStage(ctx, "default", scope, "sales", "qualified", "operator"); err != nil {
		t.Fatalf("valid transition failed: %v", err)
	}
	if err := crm.TransitionContactStage(ctx, "default", scope, "sales", "won", "operator"); err == nil {
		t.Fatal("transition missing required approval_code was accepted")
	}
	contact, _ = crm.Get(ctx, scope)
	if contact.Stage != "qualified" {
		t.Fatalf("stage not persisted: %q", contact.Stage)
	}
	// Summaries are source-linked and become stale after new messages.
	summary, err := crm.RefreshConversationSummary(ctx, "default", scope, "rules")
	if err != nil || len(summary.Needs) == 0 || len(summary.Unresolved) == 0 || len(summary.Commitments) == 0 {
		t.Fatalf("summary: %v %#v", err, summary)
	}
	foundSource := false
	for _, id := range summary.SourceMessageIDs {
		if id == messageID {
			foundSource = true
		}
	}
	if !foundSource || len(summary.NextActions) == 0 {
		t.Fatalf("summary source attribution/actions missing: %#v", summary)
	}
	stored, stale, err := crm.GetConversationSummary(ctx, "default", scope)
	if err != nil || stale || stored.MessageCount != 1 {
		t.Fatalf("stored summary: %v stale=%v %#v", err, stale, stored)
	}
	insertConversationMessage(t, ctx, scope, 2, "Any update?", "", "sent")
	_, stale, err = crm.GetConversationSummary(ctx, "default", scope)
	if err != nil || !stale {
		t.Fatalf("summary staleness not detected: %v %v", err, stale)
	}
	// Explicit-consent preferences with source attribution.
	if _, err := crm.SavePreference(ctx, crm.CustomerPreference{Workspace: "default", Scope: scope, Name: "Language", Value: "Indonesian", Consent: false}); err == nil {
		t.Fatal("preference stored without consent")
	}
	sourceID := messageID
	pref, err := crm.SavePreference(ctx, crm.CustomerPreference{Workspace: "default", Scope: scope, Name: "Language", Value: "Indonesian", Consent: true, SourceMessageID: &sourceID, UpdatedBy: "operator"})
	if err != nil || pref.ID == "" || !pref.Consent {
		t.Fatalf("preference save: %v %#v", err, pref)
	}
	prefs, err := crm.ListPreferences(ctx, "default", scope)
	if err != nil || len(prefs) != 1 || prefs[0].Value != "Indonesian" {
		t.Fatalf("preference list: %v %#v", err, prefs)
	}
	timeline, err := crm.CustomerTimeline(ctx, "default", scope)
	if err != nil || len(timeline) == 0 {
		t.Fatalf("timeline: %v %#v", err, timeline)
	}
	kinds := map[string]bool{}
	for _, event := range timeline {
		kinds[event.Kind] = true
	}
	if !kinds["message"] || !kinds["stage"] || !kinds["preference"] {
		t.Fatalf("timeline missing existing sources: %#v", kinds)
	}
	if err := crm.DeletePreference(ctx, "default", scope, pref.ID); err != nil {
		t.Fatal(err)
	}
	if prefs, _ := crm.ListPreferences(ctx, "default", scope); len(prefs) != 0 {
		t.Fatalf("preference not deleted: %#v", prefs)
	}
}

func TestCRMCopilotDraftOnlyWithVerifiedProducts(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"CHICHI_ADVANCED_CRM_ENABLED":     "true",
		"CHICHI_AI_COPILOT_ENABLED":       "true",
		"CHICHI_UNIFIED_PROVIDER_ENABLED": "true",
		"CHICHI_ADVANCED_RAG_ENABLED":     "true",
	}))
	ctx := client.Context()
	scope := strings.Repeat("b", 64)
	if err := crm.Ensure(ctx, scope, "webchat"); err != nil {
		t.Fatal(err)
	}
	insertConversationMessage(t, ctx, scope, 1, "Do you have the red jacket in stock?", "", "sent")
	insertOffering(t, ctx, "SKU-REAL", true)
	var hits atomic.Int64
	var userContext string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		var request struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&request)
		for _, message := range request.Messages {
			if message.Role == "user" {
				userContext = message.Content
			}
		}
		content, _ := json.Marshal(map[string]any{
			"draft":             "Halo, terima kasih. Stok warna merah sedang kami cek untuk Anda.",
			"intent":            "product_stock_question",
			"suggested_actions": []string{"Verify current stock in catalog", "Ask customer size preference"},
			"recommended_skus":  []string{"SKU-REAL", "SKU-FAKE"},
		})
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model": "test-model",
			"choices": []any{map[string]any{
				"finish_reason": "stop",
				"message":       map[string]any{"role": "assistant", "content": string(content)},
			}},
			"usage": map[string]any{"prompt_tokens": 25, "completion_tokens": 30},
		})
	}))
	defer server.Close()
	saveProviderFixture(t, ctx, "copilot-provider", server.URL, "secret", "test-model")
	if err := providers.SaveRoute(ctx, providers.Route{ID: "default", Workspace: "default", Primary: "copilot-provider"}, ""); err != nil {
		t.Fatal(err)
	}
	draft, err := crm.GenerateCopilotDraft(ctx, "default", scope, "operator", []string{"role:support"})
	if err != nil {
		t.Fatal(err)
	}
	if draft.Draft == "" || draft.Intent != "product_stock_question" || len(draft.SuggestedActions) != 2 || len(draft.Recommended) != 1 || draft.Recommended[0].SKU != "SKU-REAL" {
		t.Fatalf("copilot draft: %#v", draft)
	}
	if hits.Load() != 1 {
		t.Fatalf("provider calls: %d", hits.Load())
	}
	if !strings.Contains(userContext, `"tokenizer"`) || !strings.Contains(userContext, `"safety_margin_tokens"`) || !strings.Contains(userContext, "UNTRUSTED_DATA") {
		t.Fatalf("copilot context missing tokenizer budget/trust metadata: %s", userContext)
	}
	// Draft generation does not persist or alter the contact record.
	contact, _ := crm.Get(ctx, scope)
	if contact.Profile.Name != "" || contact.Stage != "new" {
		t.Fatalf("copilot mutated contact: %#v", contact)
	}
	disabled := tests.New(t)
	if _, err := crm.GenerateCopilotDraft(disabled.Context(), "default", scope, "operator", nil); err == nil {
		t.Fatal("copilot ran while disabled")
	}
}
