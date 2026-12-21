package workflow

import (
	"errors"
	"fmt"
	"strings"
)

type Template struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Category    string     `json:"category"`
	Definition  Definition `json:"definition"`
}

func templateDefinition(slug, name, description, agentID string) Definition {
	return Definition{
		SchemaVersion: SchemaVersion,
		ID:            "template-" + slug,
		Workspace:     "default",
		Name:          name,
		Description:   description,
		Version:       1,
		Trigger:       Trigger{Type: "incoming_message", Config: map[string]any{"channel": "any"}},
		Nodes: []Node{
			{ID: "start", Type: "incoming_message", Name: "Incoming message", Position: Position{X: 40, Y: 120}},
			{ID: "assistant", Type: "agent", Name: "AI assistant", Config: map[string]any{"agent_id": agentID, "read_only": true}, Position: Position{X: 300, Y: 120}},
			{ID: "end", Type: "end", Name: "End", Position: Position{X: 560, Y: 120}},
		},
		Edges: []Edge{
			{From: "start", FromPort: "out", To: "assistant", ToPort: "in"},
			{From: "assistant", FromPort: "out", To: "end", ToPort: "in"},
		},
		Limits:      Limits{MaxSteps: 20, MaxParallel: 2, MaxDurationMS: 45000},
		Permissions: Permissions{},
		Metadata:    map[string]any{"template": true, "category": slug},
	}
}

// BuiltinTemplates returns declarative starter workflows using the exact same
// schema as user-authored workflows. They contain no credentials or side
// effects and require explicit editing before enabling external actions.
func BuiltinTemplates() []Template {
	specs := []struct {
		slug, name, category, description string
	}{
		{"customer-support", "Customer Support", "support", "Answer customers from approved knowledge and hand off when unsure."},
		{"sales-assistant", "Sales Assistant", "sales", "Qualify interest, recommend published products and avoid unverified claims."},
		{"lead-qualification", "Lead Qualification", "sales", "Collect budget, timeline and requirements for follow-up."},
		{"product-recommendation", "Product Recommendation", "retail", "Recommend published catalog items from customer needs."},
		{"booking-assistant", "Booking Assistant", "services", "Collect booking preferences and prepare a human-reviewed request."},
		{"faq-assistant", "FAQ Assistant", "support", "Answer frequently asked questions with grounded citations."},
		{"customer-followup", "Customer Follow-up", "crm", "Draft a contextual follow-up without sending automatically."},
		{"order-status", "Order Status Assistant", "support", "Guide order status requests through approved private lookup."},
		{"retail-business", "Retail Business", "retail", "Support product discovery, availability and policy questions."},
		{"restaurant", "Restaurant", "hospitality", "Answer menu, hours and reservation questions."},
		{"hotel", "Hotel", "hospitality", "Answer room, facility and booking questions."},
		{"clinic", "Clinic", "healthcare", "Answer service and schedule questions without medical diagnosis."},
		{"education", "Education", "education", "Answer enrollment and course information from approved sources."},
		{"professional-services", "Professional Services", "services", "Intake client requests and prepare a consultation handoff."},
	}
	out := make([]Template, 0, len(specs))
	for _, spec := range specs {
		name := spec.name
		agentID := "template-" + strings.TrimSuffix(spec.slug, "-assistant") + "-assistant"
		def := templateDefinition(spec.slug, name, spec.description, agentID)
		out = append(out, Template{
			ID: spec.slug, Name: name, Description: spec.description, Category: spec.category, Definition: def,
		})
	}
	return out
}

func FindTemplate(id string) (Template, bool) {
	for _, template := range BuiltinTemplates() {
		if template.ID == id {
			return template, true
		}
	}
	return Template{}, false
}

// InstantiateTemplate creates a new draft workflow ID in the target workspace.
func InstantiateTemplate(template Template, workspace, workflowID, name string) (Definition, error) {
	if workflowID == "" {
		workflowID = template.Definition.ID
	}
	if name == "" {
		name = template.Name
	}
	if workspace == "" {
		workspace = "default"
	}
	def := template.Definition.Clone()
	def.ID, def.Workspace, def.Name, def.Version = workflowID, workspace, name, 0
	if err := ValidateDefinition(def, BuiltinRegistry()); err != nil {
		return Definition{}, err
	}
	return def, nil
}

func validateTemplate(t Template) error {
	if t.ID == "" || strings.TrimSpace(t.Name) == "" || !slugPattern.MatchString("template-"+t.ID) {
		return errors.New("invalid template metadata")
	}
	if err := ValidateDefinition(t.Definition, BuiltinRegistry()); err != nil {
		return fmt.Errorf("template %s invalid: %w", t.ID, err)
	}
	return nil
}
