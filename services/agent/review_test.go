package agent

import (
	"context"
	"encoding/json"
	"testing"

	"app/services/agent/providers"

	adksession "google.golang.org/adk/session"
)

type scriptedReviewProvider struct {
	cfg     providers.Config
	replies []providers.Response
	calls   int
}

func (p *scriptedReviewProvider) Config() providers.Config { return p.cfg }
func (p *scriptedReviewProvider) Capabilities() providers.Capabilities {
	return providers.CapabilitiesFor(p.cfg)
}
func (p *scriptedReviewProvider) Complete(_ context.Context, _ providers.Request) (providers.Response, error) {
	if p.calls >= len(p.replies) {
		return providers.Response{}, context.Canceled
	}
	resp := p.replies[p.calls]
	p.calls++
	resp.Provider = string(p.cfg.Type)
	resp.Model = p.cfg.Model
	return resp, nil
}

func toolCallResponse(id, name string, args any) providers.Response {
	raw, _ := json.Marshal(args)
	return providers.Response{ToolCalls: []providers.ToolCall{{ID: id, Name: name, Arguments: raw}}}
}

func reviewTestRuntime(t *testing.T, replies []providers.Response) (*scriptedReviewProvider, *unifiedRuntime) {
	t.Helper()
	previous := newADKSessionService
	newADKSessionService = func() adksession.Service { return adksession.InMemoryService() }
	t.Cleanup(func() { newADKSessionService = previous })
	fake := &scriptedReviewProvider{replies: replies}
	cfg := providers.Config{
		ID: "review-provider", Workspace: "default", Type: providers.TypeOpenAICompatible,
		DisplayName: "Review", BaseURL: "https://example.com/v1", Model: "review-model", Enabled: true,
	}
	registry := providers.NewRegistry()
	if err := registry.RegisterFactory(providers.TypeOpenAICompatible, func(c providers.Config) (providers.Provider, error) {
		fake.cfg = c
		return fake, nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(cfg); err != nil {
		t.Fatal(err)
	}
	route := providers.Route{ID: "default", Workspace: "default", Primary: "review-provider", MaxAttempts: 1}
	return fake, &unifiedRuntime{
		workspace: "default", registry: registry, router: providers.NewRouter(registry),
		routes: map[string]providers.Route{"default": route},
	}
}

func TestReviewBlocksDraftBeforeMutation(t *testing.T) {
	for _, decision := range []string{"allow", "deny", "uncertain", "invalid"} {
		t.Run(decision, func(t *testing.T) {
			prepared := 0
			fake, unified := reviewTestRuntime(t, []providers.Response{
				toolCallResponse("draft", "prepare_business_request", map[string]any{
					"kind": "checkout", "items": []map[string]any{{"sku": "A", "quantity": 1}}, "slot": nil,
				}),
				toolCallResponse("review", "assess_candidate", map[string]any{"decision": decision}),
			})
			studio := StudioConfig{Default: "support", Agents: []Profile{{
				ID: "support", Name: "Support", RouteID: "default",
				Commerce: true, RestrictTools: true, Tools: []string{"prepare_business_request"},
			}}}
			opts := RunOptions{
				Studio: studio.Select("wa"), Workspace: "default", unified: unified,
				IntentReview: true,
				Prepare: func(context.Context, RequestArgs) (string, error) {
					prepared++
					return "draft", nil
				},
			}
			outcome, err := RunDetailed(context.Background(), Config{}, "I want A", nil, "", opts)
			if decision == "allow" {
				if err != nil || prepared != 1 || outcome.Output != "draft" {
					t.Fatalf("allow failed: %v %#v prepared=%d", err, outcome, prepared)
				}
			} else if err != ErrHumanHandoff || prepared != 0 {
				t.Fatalf("denied draft executed: %v prepared=%d", err, prepared)
			}
			if fake.calls != 2 {
				t.Fatalf("expected main call plus review call, got %d", fake.calls)
			}
		})
	}
}

func TestReviewerBudgetAndInvalidTool(t *testing.T) {
	fake, unified := reviewTestRuntime(t, []providers.Response{
		toolCallResponse("bad", "prepare_business_request", map[string]any{}),
	})
	um, err := unified.resolve(Profile{})
	if err != nil {
		t.Fatal(err)
	}
	options := RunOptions{unified: unified, resolvedUnified: um, runtimeName: "google_adk"}
	budget := 0
	if reviewDecision(context.Background(), Config{}, options, Profile{}, &budget, "intent", "buy", nil, nil, RequestArgs{}, nil) || fake.calls != 0 {
		t.Fatal("budget exceeded")
	}
	budget = 1
	if reviewDecision(context.Background(), Config{}, options, Profile{}, &budget, "intent", "buy", nil, nil, RequestArgs{}, nil) || budget != 0 || fake.calls != 1 {
		t.Fatal("invalid review accepted")
	}
}

func TestResponseRepairMustBeReviewedAgain(t *testing.T) {
	for _, final := range []string{"allow", "deny", "uncertain"} {
		t.Run(final, func(t *testing.T) {
			fake, unified := reviewTestRuntime(t, []providers.Response{
				toolCallResponse("1", "respond", map[string]any{"reply": "bad answer"}),
				toolCallResponse("2", "assess_candidate", map[string]any{"decision": "deny"}),
				toolCallResponse("3", "rewrite_response", map[string]any{"reply": "corrected"}),
				toolCallResponse("4", "assess_candidate", map[string]any{"decision": final}),
			})
			studio := StudioConfig{Default: "support", Agents: []Profile{{ID: "support", Name: "Support", RouteID: "default"}}}
			outcome, err := RunDetailed(context.Background(), Config{}, "hello", nil, "", RunOptions{
				Studio: studio.Select("wa"), Workspace: "default", unified: unified,
				ResponseReview: true, ResponseRepair: true,
			})
			if final == "allow" {
				if err != nil || outcome.Output != "corrected" {
					t.Fatalf("repair failed: %v %#v", err, outcome)
				}
			} else if err != ErrHumanHandoff || outcome.Output != "" {
				t.Fatalf("unreviewed repair accepted: %v %#v", err, outcome)
			}
			if fake.calls != 4 {
				t.Fatalf("expected four model calls, got %d", fake.calls)
			}
		})
	}
}
