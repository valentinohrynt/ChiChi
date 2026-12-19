package feature_test

import (
	"testing"

	"app/services/crm"
	"app/tests"
)

func TestAdvancedCRMFieldValuesScoringSegmentsAndPipelines(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	def := crm.FieldDefinition{ID: "budget", Workspace: "default", Name: "Budget", Type: crm.FieldNumber, Required: true}
	rev, err := crm.SaveFieldDefinition(ctx, def, "")
	if err != nil || rev == "" {
		t.Fatalf("save field: %v", err)
	}
	var savedDef crm.FieldDefinition
	defs, err := crm.ListFieldDefinitions(ctx, "default")
	if err != nil || len(defs) != 1 {
		t.Fatalf("list fields: %v %#v", err, defs)
	}
	savedDef = defs[0]
	if savedDef.Revision != rev {
		t.Fatal("field revision mismatch")
	}
	scope := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	valueRev, err := crm.SetFieldValue(ctx, "default", scope, "budget", 2500, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := crm.SetFieldValue(ctx, "default", scope, "budget", "not a number", ""); err == nil {
		t.Fatal("invalid field value accepted")
	}
	if _, err := crm.SetFieldValue(ctx, "default", scope, "budget", 3000, "stale-rev"); err == nil {
		t.Fatal("stale field revision accepted")
	}
	values, err := crm.GetFieldValues(ctx, "default", scope)
	if err != nil || len(values) != 1 || values[0].Value.(float64) != 2500 || values[0].Revision != valueRev {
		t.Fatalf("field values: %v %#v", err, values)
	}

	rule := crm.ScoringRule{ID: "budget-rule", Workspace: "default", Name: "Budget qualified", Enabled: true, Conditions: []crm.ScoringCondition{{Field: "fields.budget", Operator: "gte", Value: 2000, Points: 60}}}
	ruleRev, err := crm.SaveScoringRule(ctx, rule, "")
	if err != nil || ruleRev == "" {
		t.Fatalf("save rule: %v", err)
	}
	rules, err := crm.ListScoringRules(ctx, "default")
	if err != nil || len(rules) != 1 || !rules[0].Enabled {
		t.Fatalf("list rules: %v %#v", err, rules)
	}
	score := crm.EvaluateLeadScore(rules, crm.LeadFeatures{Stage: "lead", Fields: map[string]any{"budget": 2500}})
	if score.Score != 60 {
		t.Fatalf("score: %#v", score)
	}
	record := crm.LeadScoreRecord{Workspace: "default", Scope: scope, Score: score.Score, Source: "rules", Contributions: score.Contributions}
	if err := crm.SaveLeadScore(ctx, record); err != nil {
		t.Fatal(err)
	}
	if err := crm.SaveLeadScore(ctx, crm.LeadScoreRecord{Workspace: "default", Scope: scope, Score: 90, Source: "manual", Actor: "admin"}); err == nil {
		t.Fatal("manual override without reason accepted")
	}
	if err := crm.OverrideLeadScore(ctx, "default", scope, 90, "admin", "verified by sales call"); err != nil {
		t.Fatal(err)
	}
	history, err := crm.LeadScoreHistory(ctx, "default", scope)
	if err != nil || len(history) != 2 || history[0].Source != "manual" || history[0].Score != 90 {
		t.Fatalf("score history: %v %#v", err, history)
	}

	segment := crm.Segment{ID: "high-budget", Workspace: "default", Name: "High Budget", Filter: crm.SegmentFilter{Stages: []string{"lead"}, Conditions: []crm.SegmentCondition{{Field: "fields.budget", Operator: "gte", Value: 1000}}}}
	if _, err := crm.SaveSegment(ctx, segment, ""); err != nil {
		t.Fatal(err)
	}
	segments, err := crm.ListSegments(ctx, "default")
	if err != nil || len(segments) != 1 || segments[0].Name != "High Budget" {
		t.Fatalf("segments: %v %#v", err, segments)
	}
	pipeline := crm.PipelineDefinition{ID: "sales", Workspace: "default", Name: "Sales", Stages: []crm.PipelineStage{
		{ID: "new", Name: "New", Order: 1, AllowedTransitions: []string{"qualified"}},
		{ID: "qualified", Name: "Qualified", Order: 2, RequiredFields: []string{"budget"}, AllowedTransitions: []string{"won"}},
		{ID: "won", Name: "Won", Order: 3},
	}}
	if _, err := crm.SavePipeline(ctx, pipeline, ""); err != nil {
		t.Fatal(err)
	}
	loaded, err := crm.GetPipeline(ctx, "default", "sales")
	if err != nil || loaded.Revision == "" || len(loaded.Stages) != 3 {
		t.Fatalf("pipeline: %v %#v", err, loaded)
	}
	if err := loaded.CanTransition("new", "qualified", map[string]any{"budget": 2500}); err != nil {
		t.Fatal(err)
	}
}
