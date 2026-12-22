package agent

import (
	"context"
	"strings"
	"testing"

	"app/services/agent/adk"
)

func TestADKRespondToolSurfaceAndValidation(t *testing.T) {
	state := &adkTurnToolState{
		results:    map[string]string{},
		docResults: map[string][]string{},
		specs: map[string]adk.ToolSpec{
			"respond":          {Name: "respond"},
			"finish":           {Name: "finish"},
			"search_offerings": {Name: "search_offerings"},
		},
		turn: newADKTurnBudget(3),
	}
	names := func(specs []adk.ToolSpec) map[string]bool {
		out := map[string]bool{}
		for _, spec := range specs {
			out[spec.Name] = true
		}
		return out
	}

	initial := names(state.dynamicTools(adk.StepInfo{}))
	if !initial["respond"] || !initial["finish"] || !initial["search_offerings"] {
		t.Fatalf("initial ADK tool surface missing expected tools: %#v", initial)
	}
	state.results["result_1"] = "verified catalog result"
	afterResult := names(state.dynamicTools(adk.StepInfo{}))
	if afterResult["respond"] || !afterResult["finish"] || !afterResult["search_offerings"] {
		t.Fatalf("respond must be withdrawn after verified results: %#v", afterResult)
	}

	call := adk.ToolCall{Name: "respond", ArgumentsRaw: []byte(`{"reply":"claimed answer"}`)}
	if _, err := state.handleRespond(context.Background(), call); err == nil || !strings.Contains(err.Error(), "verified tool results require finish") {
		t.Fatalf("respond after verified results was not rejected with a classified reason: %v", err)
	}

	state.results = map[string]string{}
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"malformed arguments", `{"reply":`, "malformed respond arguments"},
		{"unknown field", `{"reply":"ok","extra":"x"}`, "malformed respond arguments"},
		{"empty reply", `{"reply":"   "}`, "respond reply is empty"},
		{"oversized reply", `{"reply":"` + strings.Repeat("x", 2001) + `"}`, "respond reply exceeds 2000 characters"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := state.handleRespond(context.Background(), adk.ToolCall{Name: "respond", ArgumentsRaw: []byte(tc.raw)})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("unexpected respond validation error: %v", err)
			}
		})
	}
	ok, err := state.handleRespond(context.Background(), adk.ToolCall{Name: "respond", ArgumentsRaw: []byte(`{"reply":"general answer"}`)})
	if err != nil || ok["output"] != "general answer" {
		t.Fatalf("valid general respond rejected: result=%#v err=%v", ok, err)
	}
}
