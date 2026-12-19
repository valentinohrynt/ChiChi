package runtime_test

import (
	"context"
	"errors"
	"testing"
	"time"

	agentruntime "app/services/agent/runtime"
	"app/services/agent/runtime/native"
)

func TestRegistrySelectionAndNativeAdapter(t *testing.T) {
	registry := agentruntime.NewRegistry(agentruntime.RuntimeNative)
	rt := native.New(func(ctx context.Context, input agentruntime.RunInput) (string, agentruntime.Usage, []agentruntime.Step, error) {
		return "answer:" + input.Input, agentruntime.Usage{InputTokens: 3, OutputTokens: 2}, []agentruntime.Step{{Type: "model"}}, nil
	})
	if err := registry.Register(rt); err != nil {
		t.Fatal(err)
	}
	selected, err := registry.Resolve("")
	if err != nil || selected.Name() != agentruntime.RuntimeNative {
		t.Fatalf("default selection: %v %#v", err, selected)
	}
	if _, err := registry.Resolve(agentruntime.RuntimeADK); !errors.Is(err, agentruntime.ErrNoRuntime) {
		t.Fatalf("missing explicit runtime accepted: %v", err)
	}
	fake := fakeRuntime{name: agentruntime.RuntimeADK}
	_ = registry.Register(fake)
	selected, err = registry.Resolve(agentruntime.RuntimeADK)
	if err != nil || selected.Name() != agentruntime.RuntimeADK {
		t.Fatalf("explicit override: %v %#v", err, selected)
	}
	result, err := rt.Run(context.Background(), agentruntime.RunInput{Input: "hello", AgentID: "a"})
	if err != nil || result.Output != "answer:hello" || result.Status != agentruntime.StatusCompleted || result.TraceID == "" || result.RunID == "" {
		t.Fatalf("native result: %v %#v", err, result)
	}
	// Token budget is enforced.
	result, err = rt.Run(context.Background(), agentruntime.RunInput{Input: "hello", MaxTokenBudget: 2})
	if err == nil || result.Status != agentruntime.StatusFailed || result.Error.Class != "limit" {
		t.Fatalf("budget not enforced: %v %#v", err, result)
	}
	// Context timeout is classified and propagated.
	slow := native.New(func(ctx context.Context, _ agentruntime.RunInput) (string, agentruntime.Usage, []agentruntime.Step, error) {
		<-ctx.Done()
		return "", agentruntime.Usage{}, nil, ctx.Err()
	})
	result, err = slow.Run(context.Background(), agentruntime.RunInput{Input: "slow", Timeout: 20 * time.Millisecond})
	if !errors.Is(err, context.DeadlineExceeded) || result.Error.Class != "timeout" || !result.Error.Retryable {
		t.Fatalf("timeout result: %v %#v", err, result)
	}
	if _, err := rt.Run(context.Background(), agentruntime.RunInput{}); err == nil {
		t.Fatal("empty input accepted")
	}
}

type fakeRuntime struct{ name string }

func (f fakeRuntime) Name() string { return f.name }
func (f fakeRuntime) Run(context.Context, agentruntime.RunInput) (agentruntime.RunResult, error) {
	return agentruntime.RunResult{Status: agentruntime.StatusCompleted}, nil
}
