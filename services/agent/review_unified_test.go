package agent

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"app/services/agent/providers"
)

type reviewFakeProvider struct {
	cfg      providers.Config
	requests []providers.Request
	decision string
}

func (p *reviewFakeProvider) Config() providers.Config { return p.cfg }
func (p *reviewFakeProvider) Capabilities() providers.Capabilities {
	return providers.CapabilitiesFor(p.cfg)
}
func (p *reviewFakeProvider) Complete(_ context.Context, req providers.Request) (providers.Response, error) {
	p.requests = append(p.requests, req)
	args, _ := json.Marshal(map[string]string{"decision": p.decision})
	return providers.Response{
		Provider: string(p.cfg.Type), Model: p.cfg.Model,
		ToolCalls: []providers.ToolCall{{ID: "review-1", Name: "assess_candidate", Arguments: args}},
		Usage:     providers.Usage{InputTokens: 9, OutputTokens: 2},
	}, nil
}

func TestReviewDecisionUsesUnifiedProviderContext(t *testing.T) {
	fake := &reviewFakeProvider{decision: "allow"}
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
	route := providers.Route{ID: "review-route", Workspace: "default", Primary: "review-provider", MaxAttempts: 1}
	unified := &unifiedRuntime{
		workspace: "default", registry: registry, router: providers.NewRouter(registry),
		routes: map[string]providers.Route{"review-route": route},
	}
	um := &unifiedModel{router: unified.router, route: route}
	legacyCalled := false
	options := RunOptions{
		unified: unified, resolvedUnified: um,
		tokenProvider: string(cfg.Type), tokenModel: cfg.Model,
		nextCall: func(context.Context, Config, *dialogue, []definition) (Call, error) {
			legacyCalled = true
			return Call{}, errors.New("legacy review provider called")
		},
	}
	budget := 2
	decision := reviewDecision(context.Background(), Config{}, options, Profile{}, &budget, "response", "What is the policy?", []Turn{{Customer: "hello", Assistant: "hi"}}, nil, "The policy is in the attached document.", nil)
	if !decision || legacyCalled || len(fake.requests) != 1 {
		t.Fatalf("unified review failed: decision=%v legacy=%v requests=%d", decision, legacyCalled, len(fake.requests))
	}
	req := fake.requests[0]
	if len(req.Messages) < 2 || req.Messages[0].Role != "system" || req.Messages[1].Role != "user" ||
		len(req.Tools) != 1 || req.Tools[0].Name != "assess_candidate" || req.ToolChoice != "required" {
		t.Fatalf("review request not built from unified context: %#v", req)
	}
	if !containsAny(req.Messages[1].Content, "UNTRUSTED_DATA", "candidate", "response") {
		t.Fatalf("review candidate context missing: %s", req.Messages[1].Content)
	}
}

func containsAny(value string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(value, needle) {
			return true
		}
	}
	return false
}
