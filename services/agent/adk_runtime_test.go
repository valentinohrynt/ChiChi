package agent

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	"app/services/agent/adk"
	"app/services/agent/providers"
	agentruntime "app/services/agent/runtime"
	"app/services/runtimeoptions"

	adksession "google.golang.org/adk/session"
)

type captureProvider struct {
	mu       sync.Mutex
	cfg      providers.Config
	requests []providers.Request
	reply    string
}

func (p *captureProvider) Config() providers.Config { return p.cfg }
func (p *captureProvider) Capabilities() providers.Capabilities {
	return providers.CapabilitiesFor(p.cfg)
}
func (p *captureProvider) Complete(_ context.Context, req providers.Request) (providers.Response, error) {
	p.mu.Lock()
	p.requests = append(p.requests, req)
	reply := p.reply
	p.mu.Unlock()
	args, _ := json.Marshal(map[string]string{"reply": reply})
	return providers.Response{
		Provider: string(p.cfg.Type), Model: p.cfg.Model,
		ToolCalls: []providers.ToolCall{{ID: "call-1", Name: "respond", Arguments: args}},
		Usage:     providers.Usage{InputTokens: 13, OutputTokens: 5},
	}, nil
}

func TestADKTurnBuilderProducesNativePlanAndFiltersTools(t *testing.T) {
	runtimeoptions.Configure(map[string]string{
		"CHICHI_ADK_ENABLED": "true",
	})
	t.Cleanup(func() { runtimeoptions.Configure(nil) })
	fp := &captureProvider{reply: "adk native"}
	cfg := providers.Config{
		ID: "fake", Workspace: "default", Type: providers.TypeOpenAICompatible,
		DisplayName: "Fake", BaseURL: "https://example.com/v1", Model: "test-model", Enabled: true,
	}
	registry := providers.NewRegistry()
	if err := registry.RegisterFactory(providers.TypeOpenAICompatible, func(c providers.Config) (providers.Provider, error) {
		fp.cfg = c
		return fp, nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(cfg); err != nil {
		t.Fatal(err)
	}
	route := providers.Route{ID: "support-route", Workspace: "default", Primary: "fake", MaxAttempts: 1}
	unified := &unifiedRuntime{
		workspace: "default", registry: registry, router: providers.NewRouter(registry),
		routes: map[string]providers.Route{"support-route": route},
	}
	studio := StudioConfig{
		Default: "support",
		Agents: []Profile{{
			ID: "support", Name: "Support", RouteID: "support-route", Runtime: "adk",
			Commerce: true, RestrictTools: true, Tools: []string{"search_offerings"},
		}},
	}
	options := RunOptions{
		Studio:    &StudioRuntime{Config: studio, Current: studio.Agents[0]},
		Workspace: "default", unified: unified, runtimeName: agentruntime.RuntimeADK,
		nextCall: func(context.Context, Config, *dialogue, []definition) (Call, error) {
			return Call{}, errors.New("legacy loop must not run for ADK")
		},
	}
	builder := &adkTurnBuilder{
		rootConfig: Config{Business: "Demo Shop"}, rootOptions: options,
		workspace: "default", runID: "run-adk", traceID: "trace-adk",
		metrics: &runMetrics{}, budget: newADKTurnBudget(5), maxDepth: 2,
		visited: map[string]bool{}, question: "hello",
	}
	plan, err := builder.buildPlan(context.Background(), agentruntime.RunInput{Input: "hello", Workspace: "default"})
	if err != nil {
		t.Fatal(err)
	}
	if plan.Budget.SafetyMarginTokens <= 0 || plan.Counter == nil || plan.Instruction == "" {
		t.Fatalf("model-aware budget/instruction missing from ADK plan: %#v", plan)
	}
	if len(plan.Input.Parts) == 0 || !strings.Contains(plan.Input.Parts[0].Text, `"tokenizer"`) ||
		!strings.Contains(plan.Input.Parts[0].Text, `"safety_margin_tokens"`) {
		t.Fatalf("shared context tokenizer metadata missing from ADK input: %#v", plan.Input)
	}
	if plan.Model == nil || plan.Model.Name() != "test-model" {
		t.Fatalf("ADK model adapter not configured: %#v", plan.Model)
	}
	native := adk.NewNative(adksession.InMemoryService(), func(ctx context.Context, in agentruntime.RunInput) (*adk.Plan, error) {
		return builder.buildPlan(ctx, in)
	})
	result, err := native.Run(context.Background(), agentruntime.RunInput{
		Workspace: "default", ConversationID: "native-plan-session", RunID: "run-adk", TraceID: "trace-adk", Input: "hello",
	})
	if err != nil || result.Status != agentruntime.StatusCompleted || result.Output != "adk native" {
		t.Fatalf("ADK native plan execution failed: err=%v result=%#v", err, result)
	}
	if result.Metadata["adk_orchestrator"] == "" {
		t.Fatalf("ADK native orchestrator metadata missing: %#v", result.Metadata)
	}
	fp.mu.Lock()
	defer fp.mu.Unlock()
	if len(fp.requests) != 1 {
		t.Fatalf("expected one provider request through router: %d", len(fp.requests))
	}
	toolNames := map[string]bool{}
	for _, tool := range fp.requests[0].Tools {
		toolNames[tool.Name] = true
	}
	if !toolNames["search_offerings"] || !toolNames["respond"] || toolNames["get_knowledge"] || toolNames["prepare_business_request"] {
		t.Fatalf("profile tool permissions not enforced in ADK model request: %#v", toolNames)
	}
	if fp.requests[0].ToolChoice != "required" {
		t.Fatalf("ADK tool choice not enforced: %#v", fp.requests[0].ToolChoice)
	}
}
