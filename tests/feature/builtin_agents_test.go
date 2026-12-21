package feature_test

import (
	"encoding/json"
	"strings"
	"testing"

	"app/services/agent"
	"app/services/workflow"
	"app/tests"
)

func TestBuiltinAgentTemplatesAndWorkflowDefaults(t *testing.T) {
	templates := agent.BuiltinAgentTemplates()
	if len(templates) < 5 || len(templates) > 20 {
		t.Fatalf("unexpected built-in template count: %d", len(templates))
	}
	ids := map[string]bool{}
	for _, template := range templates {
		if ids[template.ID] || template.Profile.ID != template.ID || template.Profile.Name != template.Name {
			t.Fatalf("invalid or duplicate built-in agent template: %#v", template)
		}
		ids[template.ID] = true
		single := agent.StudioConfig{Agents: []agent.Profile{template.Profile}}
		if err := single.Validate(); err != nil {
			t.Fatalf("built-in template %s invalid: %v", template.ID, err)
		}
	}
	for _, workflowTemplate := range workflow.BuiltinTemplates() {
		for _, node := range workflowTemplate.Definition.Nodes {
			id, _ := node.Config["agent_id"].(string)
			if (node.Type == "agent" || node.Type == "specialist_agent") && id != "" && !ids[id] {
				t.Fatalf("workflow template %s references missing built-in agent %q", workflowTemplate.ID, id)
			}
		}
	}

	client := tests.New(t, adminEnv(nil))
	ctx := client.Context()
	studio, revision, err := agent.LoadStudio(ctx)
	if err != nil || revision != "env" || studio.Default != "" || len(studio.Agents) != len(templates) {
		t.Fatalf("fresh studio defaults: %v rev=%q default=%q agents=%d", err, revision, studio.Default, len(studio.Agents))
	}
	if err := studio.Validate(); err != nil {
		t.Fatalf("default studio invalid: %v", err)
	}
	raw, err := json.Marshal(studio)
	if err != nil || len(raw) > 28000 {
		t.Fatalf("default studio snapshot too large: %v bytes=%d", err, len(raw))
	}

	auth := client.WithHeader("Authorization", adminBasic("admin", "0123456789abcdef"))
	page := auth.Get("/admin/agents")
	page.AssertStatus(200)
	if !strings.Contains(page.Body, "template-customer-support-assistant") {
		t.Fatal("Agent Studio did not expose built-in templates")
	}

	// Built-ins and user-authored agents can be saved together.
	studio.Agents = append(studio.Agents, agent.Profile{
		ID: "custom-billing", Name: "Billing Assistant", Description: "Billing questions", Instructions: "Answer billing questions from approved knowledge.",
	})
	studio.Default = "template-customer-support-assistant"
	if err := agent.SaveStudio(ctx, studio, revision); err != nil {
		t.Fatal(err)
	}
	loaded, savedRevision, err := agent.LoadStudio(ctx)
	if err != nil || savedRevision == "env" || loaded.Default != studio.Default || len(loaded.Agents) != len(templates)+1 {
		t.Fatalf("saved studio: %v rev=%q agents=%d", err, savedRevision, len(loaded.Agents))
	}
	if profile, ok := loaded.Find("custom-billing"); !ok || profile.Name != "Billing Assistant" {
		t.Fatal("custom agent missing after save")
	}
}
