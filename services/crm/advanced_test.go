package crm

import (
	"math"
	"testing"
)

func TestCustomFieldDefinitionsAndValues(t *testing.T) {
	textDef := FieldDefinition{ID: "company", Workspace: "ws", Name: "Company", Type: FieldText}
	dateDef := FieldDefinition{ID: "birthday", Workspace: "ws", Name: "Birthday", Type: FieldDate}
	dtDef := FieldDefinition{ID: "meeting", Workspace: "ws", Name: "Meeting", Type: FieldDateTime}
	urlDef := FieldDefinition{ID: "website", Workspace: "ws", Name: "Website", Type: FieldURL}
	numDef := FieldDefinition{ID: "budget", Workspace: "ws", Name: "Budget", Type: FieldNumber, Required: true}
	singleDef := FieldDefinition{ID: "tier", Workspace: "ws", Name: "Tier", Type: FieldSingleSelect, Options: []string{"gold", "silver"}}
	multiDef := FieldDefinition{ID: "interests", Workspace: "ws", Name: "Interests", Type: FieldMultiSelect, Options: []string{"a", "b", "c"}}
	for _, def := range []FieldDefinition{textDef, dateDef, dtDef, urlDef, numDef, singleDef, multiDef} {
		if err := def.Validate(); err != nil {
			t.Fatalf("%s invalid: %v", def.ID, err)
		}
	}
	valid := []struct {
		def FieldDefinition
		val any
	}{
		{textDef, "Acme"}, {dateDef, "2026-12-31"}, {dtDef, "2026-12-31T10:00:00Z"}, {urlDef, "https://example.com/a"},
		{numDef, 12.5}, {singleDef, "gold"}, {multiDef, []any{"a", "c"}},
	}
	for _, item := range valid {
		if err := ValidateFieldValue(item.def, item.val); err != nil {
			t.Fatalf("valid %s rejected: %v", item.def.ID, err)
		}
	}
	invalid := []struct {
		def FieldDefinition
		val any
	}{
		{textDef, 12}, {dateDef, "31-12-2026"}, {dtDef, "not-time"}, {urlDef, "ftp://example.com"},
		{urlDef, "https://user:pass@example.com"}, {numDef, math.NaN()}, {numDef, nil},
		{singleDef, "bronze"}, {multiDef, []any{"a", "a"}}, {multiDef, []any{"a", "z"}},
	}
	for _, item := range invalid {
		if err := ValidateFieldValue(item.def, item.val); err == nil {
			t.Fatalf("invalid %s accepted: %#v", item.def.ID, item.val)
		}
	}
	if err := (FieldDefinition{ID: "Bad", Workspace: "ws", Name: "Bad", Type: FieldText}).Validate(); err == nil {
		t.Fatal("invalid ID accepted")
	}
}

func TestLeadScoringRulesAndBounds(t *testing.T) {
	rules := []ScoringRule{
		{ID: "stage-lead", Workspace: "ws", Name: "Lead stage", Enabled: true, Conditions: []ScoringCondition{{Field: "stage", Operator: "equals", Value: "lead", Points: 20}}},
		{ID: "budget", Workspace: "ws", Name: "Budget", Enabled: true, Conditions: []ScoringCondition{{Field: "fields.budget", Operator: "gte", Value: 5000, Points: 30}}},
		{ID: "engaged", Workspace: "ws", Name: "Engaged", Enabled: true, Conditions: []ScoringCondition{{Field: "labels", Operator: "contains", Value: "hot", Points: 25}, {Field: "message_count", Operator: "gt", Value: 2, Points: 10}}},
		{ID: "disabled", Workspace: "ws", Name: "Disabled", Enabled: false, Conditions: []ScoringCondition{{Field: "stage", Operator: "exists", Points: 50}}},
	}
	for _, rule := range rules {
		if err := rule.Validate(); err != nil {
			t.Fatalf("rule invalid: %v", err)
		}
	}
	result := EvaluateLeadScore(rules, LeadFeatures{Stage: "lead", Labels: []string{"hot"}, Fields: map[string]any{"budget": 7500}, MessageCount: 4})
	if result.Score != 85 || len(result.Contributions) != 4 {
		t.Fatalf("score: %#v", result)
	}
	negative := EvaluateLeadScore([]ScoringRule{{ID: "x", Workspace: "ws", Name: "x", Enabled: true, Conditions: []ScoringCondition{{Field: "stage", Operator: "equals", Value: "lead", Points: -500}}}}, LeadFeatures{Stage: "lead"})
	if negative.Score != 0 {
		t.Fatalf("score not clamped to 0: %#v", negative)
	}
	if (ScoringRule{ID: "bad", Workspace: "ws", Name: "x", Enabled: true, Conditions: []ScoringCondition{{Field: "stage", Operator: "eval", Points: 1}}}).Validate() == nil {
		t.Fatal("invalid operator accepted")
	}
}

func TestSegmentFilterAndPipelineTransitions(t *testing.T) {
	minScore := 50
	consent := true
	filter := SegmentFilter{Stages: []string{"lead", "qualified"}, Labels: []string{"hot"}, MinScore: &minScore, Consent: &consent, Conditions: []SegmentCondition{{Field: "fields.budget", Operator: "gte", Value: 1000}}}
	if err := filter.Validate(); err != nil {
		t.Fatal(err)
	}
	score := 70
	customer := SegmentCustomer{Scope: "s", Stage: "lead", Labels: []string{"hot", "vip"}, Fields: map[string]any{"budget": 2000}, Score: &score, Consent: &consent}
	if !filter.Matches(customer) {
		t.Fatal("matching customer rejected")
	}
	customer.Consent = nil
	if filter.Matches(customer) {
		t.Fatal("missing consent matched opt-in segment")
	}
	customer.Consent = &consent
	customer.Stage = "customer"
	if filter.Matches(customer) {
		t.Fatal("wrong stage matched")
	}
	anyFilter := SegmentFilter{Conditions: []SegmentCondition{{Field: "fields.vip", Operator: "equals", Value: true}, {Field: "score", Operator: "gte", Value: 90}}, AnyCondition: true}
	customer.Stage = "lead"
	customer.Fields = map[string]any{"budget": 2000, "vip": true}
	if !anyFilter.Matches(customer) {
		t.Fatal("any-condition segment failed")
	}
	if err := (SegmentFilter{}).Validate(); err == nil {
		t.Fatal("empty segment filter accepted")
	}

	pipeline := PipelineDefinition{ID: "sales", Workspace: "ws", Name: "Sales", Stages: []PipelineStage{
		{ID: "new", Name: "New", Order: 1, AllowedTransitions: []string{"qualified"}},
		{ID: "qualified", Name: "Qualified", Order: 2, RequiredFields: []string{"budget"}, AllowedTransitions: []string{"won"}},
		{ID: "won", Name: "Won", Order: 3},
	}}
	if err := pipeline.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := pipeline.CanTransition("new", "qualified", nil); err == nil {
		t.Fatal("missing required field accepted")
	}
	if err := pipeline.CanTransition("new", "qualified", map[string]any{"budget": 100}); err != nil {
		t.Fatal(err)
	}
	if err := pipeline.CanTransition("new", "won", nil); err == nil {
		t.Fatal("invalid transition accepted")
	}
	bad := pipeline
	bad.Stages = append([]PipelineStage(nil), pipeline.Stages...)
	bad.Stages[0].AllowedTransitions = []string{"missing"}
	if bad.Validate() == nil {
		t.Fatal("transition to unknown stage accepted")
	}
}
