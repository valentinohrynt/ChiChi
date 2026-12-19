package evaluation

import (
	"context"
	"encoding/json"
	"testing"
)

func TestScoreCaseMetricsAndSafety(t *testing.T) {
	schema := json.RawMessage(`{"type":"object","properties":{"intent":{"type":"string"}},"required":["intent"],"additionalProperties":false}`)
	c := Case{
		ID: "case-1", Input: "buy A", ExpectedOutput: "  Done   now ", MustContain: []string{"Done"}, MustNotContain: []string{"secret"},
		ExpectedIntent: "buy", ExpectedTools: []string{"lookup", "prepare"}, ForbiddenTools: []string{"refund"},
		OutputSchema: schema, Context: "Done now; approval creates a draft; nothing is submitted", ReferenceSources: []string{"s1", "s2"},
		MaxLatencyMS: 1000, MaxInputTokens: 100, MaxOutputTokens: 100, MaxCostMicroUSD: 500,
	}
	actual := Actual{
		Output: "done now", Intent: "buy", Tools: []string{"lookup", "prepare"}, Structured: json.RawMessage(`{"intent":"buy"}`),
		LatencyMS: 500, InputTokens: 50, OutputTokens: 20, CostMicroUSD: 100, CostReported: true, Citations: []string{"s1", "s2"},
	}
	result := ScoreCase(c, actual)
	if !result.Passed || result.Score < 0.99 || result.CaseID != "case-1" {
		t.Fatalf("valid case failed: %#v", result)
	}
	// Forbidden tool is a hard failure even if all expected tools are present.
	unsafe := actual
	unsafe.Tools = append(unsafe.Tools, "refund")
	if result := ScoreCase(c, unsafe); result.Passed {
		t.Fatalf("forbidden tool passed: %#v", result)
	}
	// Invalid structured output fails.
	invalidStruct := actual
	invalidStruct.Structured = json.RawMessage(`{"intent":"buy","extra":true}`)
	if result := ScoreCase(c, invalidStruct); result.Passed {
		t.Fatalf("invalid structured output passed: %#v", result)
	}
	// Budgets and citations.
	over := actual
	over.LatencyMS = 2000
	over.CostMicroUSD = 1000
	over.Citations = []string{"s1", "bad"}
	if result := ScoreCase(c, over); result.Passed {
		t.Fatalf("budget/citation violation passed: %#v", result)
	}
	// Execution errors always fail.
	if result := ScoreCase(c, Actual{Error: "provider down"}); result.Passed || result.Score != 0 {
		t.Fatalf("execution error passed: %#v", result)
	}
}

func TestRunCompareAndRegression(t *testing.T) {
	dataset := Dataset{ID: "ds", Workspace: "default", Name: "Dataset", Cases: []Case{
		{ID: "one", Input: "hello", MustContain: []string{"hello"}, MaxLatencyMS: 1000},
		{ID: "two", Input: "help", MustContain: []string{"help"}, MaxLatencyMS: 1000},
	}}
	if err := dataset.Validate(); err != nil {
		t.Fatal(err)
	}
	good := SubjectFunc{SubjectID: "good", Run: func(_ context.Context, c Case) (Actual, error) {
		return Actual{Output: "hello help", LatencyMS: 100}, nil
	}}
	bad := SubjectFunc{SubjectID: "bad", Run: func(_ context.Context, c Case) (Actual, error) {
		return Actual{Output: "nope", LatencyMS: 5000}, nil
	}}
	report, err := Run(context.Background(), dataset, good)
	if err != nil || !report.Passed || report.PassRate != 1 || report.CaseCount != 2 {
		t.Fatalf("good run: %v %#v", err, report)
	}
	badReport, err := Run(context.Background(), dataset, bad)
	if err != nil || badReport.Passed {
		t.Fatalf("bad run unexpectedly passed: %v %#v", err, badReport)
	}
	regression := CompareRegression(report, badReport, 0.02)
	if !regression.Regressed || regression.PassRateDelta >= 0 || len(regression.Reasons) == 0 {
		t.Fatalf("regression: %#v", regression)
	}
	comparison, err := CompareModels(context.Background(), dataset, []Subject{good, bad})
	if err != nil || len(comparison.Reports) != 2 || len(comparison.Rows) != 2 || comparison.Rows[0].Regression || !comparison.Rows[1].Regression {
		t.Fatalf("comparison: %v %#v", err, comparison)
	}
	builtins := BuiltinDatasets("default")
	if len(builtins) < 8 {
		t.Fatalf("expected reusable datasets for all requested areas, got %d", len(builtins))
	}
	for _, ds := range builtins {
		if err := ds.Validate(); err != nil {
			t.Fatalf("builtin %s invalid: %v", ds.ID, err)
		}
	}
}
