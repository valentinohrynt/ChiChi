package agentcontext

import (
	"testing"

	"app/services/agent/tokenizer"
)

func TestForModelAppliesUnknownCapResponseToolAndSafetyReserves(t *testing.T) {
	budget, profile, err := ForModel("mystery", "future-model", 200000, 2000, 256, 40, 6000)
	if err != nil {
		t.Fatal(err)
	}
	if profile.Confidence != tokenizer.ConfidenceConservative || budget.TotalTokens != tokenizer.HardUnknownContextWindow {
		t.Fatalf("unknown model cap not applied: %#v %#v", budget, profile)
	}
	if budget.ReservedResponseTokens != 2000 || budget.ReservedToolCallTokens != 256 || budget.SafetyMarginTokens <= 0 {
		t.Fatalf("reserves missing: %#v", budget)
	}
	available := budget.TotalTokens - budget.ReservedResponseTokens - budget.ReservedToolCallTokens - budget.SafetyMarginTokens
	if available <= 0 || budget.MaxItemTokens > (available-64)/2 {
		t.Fatalf("per-item allocation not bounded: available=%d budget=%#v", available, budget)
	}
}

func TestForModelUsesProviderModelHeuristic(t *testing.T) {
	budget, profile, err := ForModel("openai", "gpt-4o", 12000, 2000, 256, 40, 6000)
	if err != nil {
		t.Fatal(err)
	}
	if profile.Family != "openai" || profile.Confidence != tokenizer.ConfidenceHeuristic ||
		budget.TotalTokens != 12000 || budget.SafetyMarginTokens != 1200 {
		t.Fatalf("provider/model heuristic allocation mismatch: %#v %#v", budget, profile)
	}
	available := budget.TotalTokens - budget.ReservedResponseTokens - budget.ReservedToolCallTokens - budget.SafetyMarginTokens
	if available != 8544 || budget.MaxItemTokens > (available-64)/2 {
		t.Fatalf("allocation partition mismatch: available=%d budget=%#v", available, budget)
	}
}
