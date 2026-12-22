package adk

import (
	"context"
	"errors"
	"strings"
	"testing"

	agentcontext "app/services/agent/context"
	agentruntime "app/services/agent/runtime"

	adkmodel "google.golang.org/adk/model"
	adksession "google.golang.org/adk/session"
)

func TestNativeRunnerRollsBackFailedSessionInMemory(t *testing.T) {
	sessions := adksession.InMemoryService()
	failTool := errors.New("invalid response: forced failure")
	model := &scriptedLLM{responses: []*adkmodel.LLMResponse{
		functionCallResponse("call-1", "lookup", map[string]any{"q": "x"}, 3, 2),
		functionCallResponse("call-2", "finish", map[string]any{"ids": []string{"missing"}}, 4, 2),
	}}
	plan := &Plan{
		AgentName: "support", Instruction: "policy", Model: model, RequireTerminal: true,
		Budget: agentcontext.DefaultBudget(),
		Tools: []ToolSpec{
			{Name: "lookup", Description: "lookup", Parameters: map[string]any{"type": "object", "properties": map[string]any{"q": map[string]any{"type": "string"}}}, Handler: func(context.Context, ToolCall) (map[string]any, error) {
				return map[string]any{"id": "result_1", "untrusted_data": "verified value"}, nil
			}},
			{Name: "finish", Description: "finish", Parameters: map[string]any{"type": "object", "properties": map[string]any{"ids": map[string]any{"type": "array"}}}, Terminal: true, Handler: func(context.Context, ToolCall) (map[string]any, error) {
				return nil, failTool
			}},
		},
	}
	native := NewNative(sessions, func(context.Context, agentruntime.RunInput) (*Plan, error) { return plan, nil })
	if _, err := native.Run(context.Background(), agentruntime.RunInput{Workspace: "ws", ConversationID: "rollback-1", Input: "hello"}); err == nil || !strings.Contains(err.Error(), "forced failure") {
		t.Fatalf("expected failed invocation, got %v", err)
	}
	if _, err := sessions.Get(context.Background(), &adksession.GetRequest{AppName: "chichi", UserID: "ws", SessionID: "rollback-1"}); !errors.Is(err, adksession.ErrNotFound) {
		t.Fatalf("failed in-memory session was not rolled back: %v", err)
	}
}
