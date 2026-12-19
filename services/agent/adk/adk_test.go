package adk

import (
	"context"
	"encoding/json"
	"errors"
	"iter"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	agentcontext "app/services/agent/context"
	"app/services/agent/providers"
	agentruntime "app/services/agent/runtime"
	"app/services/agent/tokenizer"

	adkmodel "google.golang.org/adk/model"
	adksession "google.golang.org/adk/session"
	"google.golang.org/genai"
)

type scriptedLLM struct {
	mu        sync.Mutex
	responses []*adkmodel.LLMResponse
	requests  []*adkmodel.LLMRequest
	calls     int
}

func (f *scriptedLLM) Name() string { return "scripted-model" }

func (f *scriptedLLM) GenerateContent(ctx context.Context, req *adkmodel.LLMRequest, stream bool) iter.Seq2[*adkmodel.LLMResponse, error] {
	return func(yield func(*adkmodel.LLMResponse, error) bool) {
		if err := ctx.Err(); err != nil {
			yield(nil, err)
			return
		}
		f.mu.Lock()
		f.calls++
		f.requests = append(f.requests, req)
		var response *adkmodel.LLMResponse
		if len(f.responses) > 0 {
			response = f.responses[0]
			f.responses = f.responses[1:]
		}
		f.mu.Unlock()
		if response == nil {
			yield(nil, errors.New("script exhausted"))
			return
		}
		yield(response, nil)
	}
}

func functionCallResponse(id, name string, args map[string]any, inputTokens, outputTokens int32) *adkmodel.LLMResponse {
	part := genai.NewPartFromFunctionCall(name, args)
	part.FunctionCall.ID = id
	return &adkmodel.LLMResponse{
		Content:      genai.NewContentFromParts([]*genai.Part{part}, genai.RoleModel),
		TurnComplete: true, FinishReason: genai.FinishReasonStop,
		UsageMetadata: &genai.GenerateContentResponseUsageMetadata{
			PromptTokenCount: inputTokens, CandidatesTokenCount: outputTokens,
		},
	}
}

func TestNativeRunnerExecutesThroughADKAndPersistsSession(t *testing.T) {
	sessions := adksession.InMemoryService()
	model := &scriptedLLM{responses: []*adkmodel.LLMResponse{
		functionCallResponse("call-1", "lookup", map[string]any{"sku": "A"}, 7, 3),
		functionCallResponse("call-2", "respond", map[string]any{"reply": "final answer"}, 11, 4),
	}}
	var lookupCalls, respondCalls atomic.Int32
	var observedCalls []ToolCall
	var observedMu sync.Mutex
	plan := &Plan{
		AppName: "chichi", AgentName: "support", Description: "Support agent",
		Instruction: "Trusted system policy.",
		Model:       model,
		Input:       genai.NewContentFromText("bounded user context", genai.RoleUser),
		UserID:      "ws", RequireTerminal: true, Budget: agentcontext.DefaultBudget(),
		Tools: []ToolSpec{
			{
				Name: "lookup", Description: "Lookup a SKU",
				Parameters: map[string]any{"type": "object", "properties": map[string]any{"sku": map[string]any{"type": "string"}}, "required": []string{"sku"}},
				Handler: func(_ context.Context, call ToolCall) (map[string]any, error) {
					lookupCalls.Add(1)
					observedMu.Lock()
					observedCalls = append(observedCalls, call)
					observedMu.Unlock()
					return map[string]any{"value": "verified"}, nil
				},
			},
			{
				Name: "respond", Description: "Return the final reply",
				Parameters: map[string]any{"type": "object", "properties": map[string]any{"reply": map[string]any{"type": "string"}}, "required": []string{"reply"}},
				Terminal:   true,
				Handler: func(_ context.Context, call ToolCall) (map[string]any, error) {
					respondCalls.Add(1)
					reply, _ := call.Arguments["reply"].(string)
					return map[string]any{"output": reply}, nil
				},
			},
		},
	}
	native := NewNative(sessions, func(context.Context, agentruntime.RunInput) (*Plan, error) {
		return plan, nil
	})
	result, err := native.Run(context.Background(), agentruntime.RunInput{
		Workspace: "ws", ConversationID: "sess-1", RunID: "run-1", TraceID: "trace-1", Input: "hello",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != agentruntime.StatusCompleted || result.Output != "final answer" {
		t.Fatalf("unexpected result: %#v", result)
	}
	if result.Runtime != agentruntime.RuntimeADK || result.Usage.InputTokens != 18 || result.Usage.OutputTokens != 7 {
		t.Fatalf("ADK usage/runtime not preserved: %#v", result)
	}
	if lookupCalls.Load() != 1 || respondCalls.Load() != 1 || model.calls != 2 {
		t.Fatalf("ADK loop calls: lookup=%d respond=%d model=%d", lookupCalls.Load(), respondCalls.Load(), model.calls)
	}
	observedMu.Lock()
	if len(observedCalls) != 1 || observedCalls[0].ID != "call-1" || observedCalls[0].Workspace != "ws" ||
		observedCalls[0].RunID != "run-1" || observedCalls[0].TraceID != "trace-1" ||
		observedCalls[0].Arguments["sku"] != "A" {
		t.Fatalf("tool context not propagated: %#v", observedCalls)
	}
	observedMu.Unlock()
	if result.Metadata["adk_session_id"] != "sess-1" || result.Metadata["adk_agent"] != "support" {
		t.Fatalf("ADK metadata missing: %#v", result.Metadata)
	}
	model.mu.Lock()
	if len(model.requests) != 2 || len(model.requests[0].Config.Tools) == 0 || len(model.requests[1].Contents) < 3 {
		t.Fatalf("ADK did not pass native requests/tool history: %#v", model.requests)
	}
	model.mu.Unlock()
	got, err := sessions.Get(context.Background(), &adksession.GetRequest{AppName: "chichi", UserID: "ws", SessionID: "sess-1"})
	if err != nil || got.Session.Events().Len() < 5 {
		t.Fatalf("ADK session events not persisted: %v", err)
	}
	before := got.Session.Events().Len()

	resumeModel := &scriptedLLM{responses: []*adkmodel.LLMResponse{
		functionCallResponse("call-3", "respond", map[string]any{"reply": "second"}, 5, 2),
	}}
	resumePlan := *plan
	resumePlan.Model = resumeModel
	resumePlan.RunID, resumePlan.TraceID = "run-2", "trace-2"
	native.Prepare = func(context.Context, agentruntime.RunInput) (*Plan, error) { return &resumePlan, nil }
	result, err = native.Run(context.Background(), agentruntime.RunInput{
		Workspace: "ws", ConversationID: "sess-1", RunID: "run-2", TraceID: "trace-2", Input: "again",
	})
	if err != nil || result.Output != "second" {
		t.Fatalf("ADK resume: %v %#v", err, result)
	}
	resumeModel.mu.Lock()
	if len(resumeModel.requests) != 1 || len(resumeModel.requests[0].Contents) < 5 {
		t.Fatalf("ADK resumed request did not include persisted history: %#v", resumeModel.requests)
	}
	resumeModel.mu.Unlock()
	got, err = sessions.Get(context.Background(), &adksession.GetRequest{AppName: "chichi", UserID: "ws", SessionID: "sess-1"})
	if err != nil || got.Session.Events().Len() <= before {
		t.Fatalf("ADK resumed session was not persisted: %v before=%d", err, before)
	}
}

func TestNativeRunnerEnforcesAuthorizationLimitsAndBudget(t *testing.T) {
	t.Run("authorization fails closed", func(t *testing.T) {
		model := &scriptedLLM{responses: []*adkmodel.LLMResponse{
			functionCallResponse("call-1", "mutate", map[string]any{}, 3, 2),
		}}
		called := false
		plan := &Plan{
			AgentName: "support", Instruction: "policy", Model: model, RequireTerminal: true,
			Budget: agentcontext.DefaultBudget(),
			Tools: []ToolSpec{{
				Name: "mutate", Description: "mutate", Parameters: map[string]any{"type": "object", "properties": map[string]any{}},
				SideEffect: true,
				Authorize:  func(context.Context, ToolCall) error { return ErrToolDenied },
				Handler: func(context.Context, ToolCall) (map[string]any, error) {
					called = true
					return map[string]any{"output": "bad"}, nil
				},
			}},
		}
		native := NewNative(adksession.InMemoryService(), func(context.Context, agentruntime.RunInput) (*Plan, error) { return plan, nil })
		result, err := native.Run(context.Background(), agentruntime.RunInput{Input: "go", Workspace: "ws"})
		if err == nil || result.Status != agentruntime.StatusFailed || result.Error == nil || result.Error.Class != "permission" || called {
			t.Fatalf("authorization not enforced: err=%v result=%#v called=%v", err, result, called)
		}
	})
	t.Run("model call limit", func(t *testing.T) {
		model := &scriptedLLM{responses: []*adkmodel.LLMResponse{
			functionCallResponse("call-1", "lookup", map[string]any{}, 3, 2),
			functionCallResponse("call-2", "respond", map[string]any{"reply": "late"}, 3, 2),
		}}
		plan := &Plan{
			AgentName: "support", Instruction: "policy", Model: model, RequireTerminal: true,
			MaxModelCalls: 1, Budget: agentcontext.DefaultBudget(),
			Tools: []ToolSpec{
				{Name: "lookup", Description: "lookup", Parameters: map[string]any{"type": "object", "properties": map[string]any{}}, Handler: func(context.Context, ToolCall) (map[string]any, error) {
					return map[string]any{"ok": true}, nil
				}},
				{Name: "respond", Description: "respond", Parameters: map[string]any{"type": "object", "properties": map[string]any{}}, Terminal: true, Handler: func(context.Context, ToolCall) (map[string]any, error) {
					return map[string]any{"output": "done"}, nil
				}},
			},
		}
		native := NewNative(adksession.InMemoryService(), func(context.Context, agentruntime.RunInput) (*Plan, error) { return plan, nil })
		result, err := native.Run(context.Background(), agentruntime.RunInput{Input: "go", Workspace: "ws"})
		if err == nil || result.Error == nil || result.Error.Class != "limit" || model.calls != 1 {
			t.Fatalf("model call limit not enforced: err=%v result=%#v calls=%d", err, result, model.calls)
		}
	})
	t.Run("request budget", func(t *testing.T) {
		model := &scriptedLLM{responses: []*adkmodel.LLMResponse{
			functionCallResponse("call-1", "respond", map[string]any{"reply": "done"}, 3, 2),
		}}
		plan := &Plan{
			AgentName: "support", Instruction: strings.Repeat("trusted rule ", 300),
			Model: model, RequireTerminal: true, Budget: agentcontext.DefaultBudget(),
			Counter: tokenizer.Resolve("openai", "gpt-4o").Counter, InputLimit: 80,
			Input: genai.NewContentFromText(strings.Repeat("untrusted context ", 500), genai.RoleUser),
			Tools: []ToolSpec{{Name: "respond", Description: "respond", Parameters: map[string]any{"type": "object", "properties": map[string]any{}}, Terminal: true, Handler: func(context.Context, ToolCall) (map[string]any, error) {
				return map[string]any{"output": "done"}, nil
			}}},
		}
		native := NewNative(adksession.InMemoryService(), func(context.Context, agentruntime.RunInput) (*Plan, error) { return plan, nil })
		result, err := native.Run(context.Background(), agentruntime.RunInput{Input: "go", Workspace: "ws"})
		if err == nil || result.Error == nil || result.Error.Class != "limit" || model.calls != 0 {
			t.Fatalf("request budget not enforced before model call: err=%v result=%#v calls=%d", err, result, model.calls)
		}
	})
	t.Run("tool error redaction", func(t *testing.T) {
		model := &scriptedLLM{responses: []*adkmodel.LLMResponse{
			functionCallResponse("call-1", "broken", map[string]any{}, 3, 2),
		}}
		plan := &Plan{
			AgentName: "support", Instruction: "policy", Model: model, RequireTerminal: true,
			Budget: agentcontext.DefaultBudget(),
			Tools: []ToolSpec{{
				Name: "broken", Description: "broken", Parameters: map[string]any{"type": "object", "properties": map[string]any{}},
				Handler: func(context.Context, ToolCall) (map[string]any, error) {
					return nil, errors.New("provider failed: Bearer super-secret-token-value-123456")
				},
			}},
		}
		native := NewNative(adksession.InMemoryService(), func(context.Context, agentruntime.RunInput) (*Plan, error) { return plan, nil })
		result, err := native.Run(context.Background(), agentruntime.RunInput{Input: "go", Workspace: "ws"})
		if err == nil || result.Error == nil || strings.Contains(result.Error.Message, "super-secret-token-value") {
			t.Fatalf("tool error leaked secret: err=%v result=%#v", err, result)
		}
	})
}

func TestNativeRunnerHandoffRecoveryAndDuplicateSideEffects(t *testing.T) {
	t.Run("human handoff persists and resumes without replay", func(t *testing.T) {
		sessions := adksession.InMemoryService()
		model := &scriptedLLM{responses: []*adkmodel.LLMResponse{
			functionCallResponse("call-1", "escalate", map[string]any{}, 3, 1),
		}}
		var escalateCalls atomic.Int32
		plan := &Plan{
			AgentName: "support", Instruction: "policy", Model: model, RequireTerminal: true,
			Budget: agentcontext.DefaultBudget(),
			Tools: []ToolSpec{{
				Name: "escalate", Description: "escalate", Parameters: map[string]any{"type": "object", "properties": map[string]any{}},
				Handler: func(context.Context, ToolCall) (map[string]any, error) {
					escalateCalls.Add(1)
					return nil, ErrHumanHandoff
				},
			}},
		}
		native := NewNative(sessions, func(context.Context, agentruntime.RunInput) (*Plan, error) { return plan, nil })
		result, err := native.Run(context.Background(), agentruntime.RunInput{Workspace: "ws", ConversationID: "handoff-1", Input: "human"})
		if !errors.Is(err, ErrHumanHandoff) || result.Error == nil || result.Error.Class != "human_approval" || escalateCalls.Load() != 1 {
			t.Fatalf("handoff not classified: err=%v result=%#v calls=%d", err, result, escalateCalls.Load())
		}
		got, err := sessions.Get(context.Background(), &adksession.GetRequest{AppName: "chichi", UserID: "ws", SessionID: "handoff-1"})
		if err != nil || got.Session.Events().Len() == 0 {
			t.Fatalf("handoff session not persisted: %v", err)
		}
		before := got.Session.Events().Len()

		resumeModel := &scriptedLLM{responses: []*adkmodel.LLMResponse{
			functionCallResponse("call-2", "respond", map[string]any{"reply": "resumed"}, 3, 2),
		}}
		resume := &Plan{
			AgentName: "support", Instruction: "policy", Model: resumeModel, RequireTerminal: true,
			Budget: agentcontext.DefaultBudget(),
			Tools: []ToolSpec{
				{
					Name: "escalate", Description: "escalate", Parameters: map[string]any{"type": "object", "properties": map[string]any{}},
					Handler: func(context.Context, ToolCall) (map[string]any, error) {
						escalateCalls.Add(1)
						return nil, ErrHumanHandoff
					},
				},
				{
					Name: "respond", Description: "respond", Parameters: map[string]any{"type": "object", "properties": map[string]any{"reply": map[string]any{"type": "string"}}},
					Terminal: true, Handler: func(context.Context, ToolCall) (map[string]any, error) {
						return map[string]any{"output": "resumed"}, nil
					},
				},
			},
		}
		native.Prepare = func(context.Context, agentruntime.RunInput) (*Plan, error) { return resume, nil }
		result, err = native.Run(context.Background(), agentruntime.RunInput{Workspace: "ws", ConversationID: "handoff-1", Input: "continue"})
		if err != nil || result.Output != "resumed" || escalateCalls.Load() != 1 {
			t.Fatalf("resumed turn replayed side effect or failed: err=%v result=%#v calls=%d", err, result, escalateCalls.Load())
		}
		got, err = sessions.Get(context.Background(), &adksession.GetRequest{AppName: "chichi", UserID: "ws", SessionID: "handoff-1"})
		if err != nil || got.Session.Events().Len() <= before {
			t.Fatalf("resumed session not persisted: %v", err)
		}
	})
	t.Run("duplicate side-effecting tool call executes once", func(t *testing.T) {
		twoCalls := &adkmodel.LLMResponse{
			Content: genai.NewContentFromParts([]*genai.Part{
				func() *genai.Part {
					p := genai.NewPartFromFunctionCall("mutate", map[string]any{"sku": "A"})
					p.FunctionCall.ID = "call-a"
					return p
				}(),
				func() *genai.Part {
					p := genai.NewPartFromFunctionCall("mutate", map[string]any{"sku": "A"})
					p.FunctionCall.ID = "call-b"
					return p
				}(),
			}, genai.RoleModel),
			TurnComplete: true, FinishReason: genai.FinishReasonStop,
		}
		model := &scriptedLLM{responses: []*adkmodel.LLMResponse{
			twoCalls,
			functionCallResponse("call-c", "respond", map[string]any{"reply": "done"}, 4, 2),
		}}
		var mutations atomic.Int32
		plan := &Plan{
			AgentName: "support", Instruction: "policy", Model: model, RequireTerminal: true,
			Budget: agentcontext.DefaultBudget(),
			Tools: []ToolSpec{
				{Name: "mutate", Description: "mutate", Parameters: map[string]any{"type": "object", "properties": map[string]any{"sku": map[string]any{"type": "string"}}}, SideEffect: true,
					Handler: func(context.Context, ToolCall) (map[string]any, error) {
						mutations.Add(1)
						return map[string]any{"id": "action-1"}, nil
					}},
				{Name: "respond", Description: "respond", Parameters: map[string]any{"type": "object", "properties": map[string]any{"reply": map[string]any{"type": "string"}}}, Terminal: true,
					Handler: func(context.Context, ToolCall) (map[string]any, error) {
						return map[string]any{"output": "done"}, nil
					}},
			},
		}
		native := NewNative(adksession.InMemoryService(), func(context.Context, agentruntime.RunInput) (*Plan, error) { return plan, nil })
		result, err := native.Run(context.Background(), agentruntime.RunInput{Input: "buy", Workspace: "ws"})
		if err != nil || result.Output != "done" || mutations.Load() != 1 {
			t.Fatalf("duplicate side effect not suppressed: err=%v result=%#v mutations=%d", err, result, mutations.Load())
		}
	})
	t.Run("orphaned interrupted tool call is not replayed", func(t *testing.T) {
		ctx := context.Background()
		sessions := adksession.InMemoryService()
		created, err := sessions.Create(ctx, &adksession.CreateRequest{AppName: "chichi", UserID: "ws", SessionID: "orphan-1"})
		if err != nil {
			t.Fatal(err)
		}
		userEvent := adksession.NewEventWithContext(ctx, "inv-1")
		userEvent.Author = "user"
		userEvent.LLMResponse.Content = genai.NewContentFromText("buy", genai.RoleUser)
		if err := sessions.AppendEvent(ctx, created.Session, userEvent); err != nil {
			t.Fatal(err)
		}
		callEvent := adksession.NewEventWithContext(ctx, "inv-1")
		callEvent.Author = "support"
		part := genai.NewPartFromFunctionCall("mutate", map[string]any{"sku": "A"})
		part.FunctionCall.ID = "orphan-call"
		callEvent.LLMResponse.Content = genai.NewContentFromParts([]*genai.Part{part}, genai.RoleModel)
		if err := sessions.AppendEvent(ctx, created.Session, callEvent); err != nil {
			t.Fatal(err)
		}
		var mutations atomic.Int32
		model := &scriptedLLM{responses: []*adkmodel.LLMResponse{
			functionCallResponse("resume-1", "respond", map[string]any{"reply": "continued safely"}, 3, 2),
		}}
		plan := &Plan{
			AgentName: "support", Instruction: "policy", Model: model, RequireTerminal: true,
			Budget: agentcontext.DefaultBudget(),
			Tools: []ToolSpec{
				{Name: "mutate", Description: "mutate", Parameters: map[string]any{"type": "object", "properties": map[string]any{}}, SideEffect: true,
					Handler: func(context.Context, ToolCall) (map[string]any, error) {
						mutations.Add(1)
						return map[string]any{"ok": true}, nil
					}},
				{Name: "respond", Description: "respond", Parameters: map[string]any{"type": "object", "properties": map[string]any{"reply": map[string]any{"type": "string"}}}, Terminal: true,
					Handler: func(context.Context, ToolCall) (map[string]any, error) {
						return map[string]any{"output": "continued safely"}, nil
					}},
			},
		}
		native := NewNative(sessions, func(context.Context, agentruntime.RunInput) (*Plan, error) { return plan, nil })
		result, err := native.Run(ctx, agentruntime.RunInput{Workspace: "ws", ConversationID: "orphan-1", Input: "continue"})
		if err != nil || result.Output != "continued safely" || mutations.Load() != 0 {
			t.Fatalf("interrupted tool replayed or recovery failed: err=%v result=%#v mutations=%d", err, result, mutations.Load())
		}
	})
}

type fakeProvider struct {
	cfg  providers.Config
	resp providers.Response
	err  error
	req  providers.Request
}

func (f *fakeProvider) Config() providers.Config { return f.cfg }
func (f *fakeProvider) Capabilities() providers.Capabilities {
	return providers.CapabilitiesFor(f.cfg)
}
func (f *fakeProvider) Complete(_ context.Context, req providers.Request) (providers.Response, error) {
	f.req = req
	return f.resp, f.err
}

func TestModelAdapterConvertsRequestsResponsesAndBudget(t *testing.T) {
	fp := &fakeProvider{
		cfg: providers.Config{ID: "p", Type: providers.TypeOpenAICompatible, DisplayName: "p", BaseURL: "https://example.com/v1", Model: "m", Enabled: true},
		resp: providers.Response{
			Content: "calling tool", ToolCalls: []providers.ToolCall{{ID: "call_1", Name: "lookup", Arguments: json.RawMessage(`{"sku":"A"}`)}},
			Usage: providers.Usage{InputTokens: 7, OutputTokens: 3},
		},
	}
	var observed []providers.RouteResult
	adapter, err := NewModelAdapterWithOptions(fp, "m", ModelAdapterOptions{
		Counter: tokenizer.Resolve("openai_compatible", "m").Counter, InputLimit: 4000,
		RequireToolChoice: true, OnRouteResult: func(r providers.RouteResult) { observed = append(observed, r) },
	})
	if err != nil {
		t.Fatal(err)
	}
	temp := float32(0.2)
	req := &adkmodel.LLMRequest{
		Contents: []*genai.Content{genai.NewContentFromText("find A", genai.RoleUser)},
		Config: &genai.GenerateContentConfig{
			SystemInstruction: genai.NewContentFromText("system policy", genai.RoleUser),
			MaxOutputTokens:   128, Temperature: &temp,
			Tools: []*genai.Tool{{FunctionDeclarations: []*genai.FunctionDeclaration{{Name: "lookup", Description: "Lookup item", ParametersJsonSchema: map[string]any{"type": "object", "properties": map[string]any{"sku": map[string]any{"type": "string"}}}}}}},
		},
	}
	var responses []*adkmodel.LLMResponse
	for resp, err := range adapter.GenerateContent(context.Background(), req, false) {
		if err != nil {
			t.Fatal(err)
		}
		responses = append(responses, resp)
	}
	if len(responses) != 1 || len(fp.req.Messages) != 2 || fp.req.Messages[0].Role != "system" ||
		fp.req.ToolChoice != "required" || len(fp.req.Tools) != 1 || fp.req.MaxTokens != 128 {
		t.Fatalf("request not converted: %#v messages=%#v", fp.req, fp.req.Messages)
	}
	resp := responses[0]
	if len(resp.Content.Parts) != 2 || resp.Content.Parts[0].Text != "calling tool" ||
		resp.Content.Parts[1].FunctionCall == nil || resp.Content.Parts[1].FunctionCall.Name != "lookup" {
		t.Fatalf("response not converted: %#v", resp.Content.Parts)
	}
	if resp.UsageMetadata.PromptTokenCount != 7 || resp.UsageMetadata.CandidatesTokenCount != 3 ||
		len(observed) != 1 || len(observed[0].Attempts) != 1 || !observed[0].Attempts[0].Success {
		t.Fatalf("usage/observer not propagated: %#v %#v", resp.UsageMetadata, observed)
	}
	for _, err := range adapter.GenerateContent(context.Background(), req, true) {
		if providers.ClassifyError(err).Kind != providers.ErrUnsupported {
			t.Fatalf("streaming error not classified: %v", err)
		}
		break
	}
	small, _ := NewModelAdapterWithOptions(fp, "m", ModelAdapterOptions{
		Counter: tokenizer.Resolve("openai_compatible", "m").Counter, InputLimit: 5,
	})
	before := len(observed)
	for _, err := range small.GenerateContent(context.Background(), req, false) {
		if !errors.Is(err, agentcontext.ErrContextOverflow) {
			t.Fatalf("expected context overflow, got %v", err)
		}
		break
	}
	if len(observed) != before {
		t.Fatal("provider called despite budget rejection")
	}
}

func TestModelAdapterCancellationPropagation(t *testing.T) {
	adapter, _ := NewModelAdapter(&fakeProvider{
		cfg: providers.Config{ID: "p", Type: providers.TypeOpenAICompatible, DisplayName: "p", BaseURL: "https://example.com/v1", Model: "m", Enabled: true},
	}, "m")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	req := &adkmodel.LLMRequest{Contents: []*genai.Content{genai.NewContentFromText("hi", genai.RoleUser)}}
	for _, err := range adapter.GenerateContent(ctx, req, false) {
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancellation not propagated: %v", err)
		}
		break
	}
	_ = time.Second
}

func TestNativeRunnerBudgetsBinaryAttachmentsSeparately(t *testing.T) {
	raw := make([]byte, 256*1024)
	for i := range raw {
		raw[i] = byte(i)
	}
	model := &scriptedLLM{responses: []*adkmodel.LLMResponse{
		functionCallResponse("call-1", "respond", map[string]any{"reply": "image received"}, 10, 3),
	}}
	content := genai.NewContentFromParts([]*genai.Part{
		genai.NewPartFromText("Inspect this attached image."),
		genai.NewPartFromBytes(raw, "image/png"),
	}, genai.RoleUser)
	plan := &Plan{
		AgentName: "support", Instruction: "Trusted policy.",
		Model: model, Input: content, RequireTerminal: true,
		Counter: tokenizer.Resolve("openai", "gpt-4o").Counter, InputLimit: 600,
		Budget: agentcontext.Budget{
			TotalTokens: 2000, ReservedResponseTokens: 300, ReservedToolCallTokens: 100,
			SafetyMarginTokens: 200, MaxItems: 10, MaxItemTokens: 500,
		},
		Tools: []ToolSpec{{
			Name: "respond", Description: "respond",
			Parameters: map[string]any{"type": "object", "properties": map[string]any{"reply": map[string]any{"type": "string"}}},
			Terminal:   true,
			Handler: func(context.Context, ToolCall) (map[string]any, error) {
				return map[string]any{"output": "image received"}, nil
			},
		}},
	}
	native := NewNative(adksession.InMemoryService(), func(context.Context, agentruntime.RunInput) (*Plan, error) { return plan, nil })
	result, err := native.Run(context.Background(), agentruntime.RunInput{Input: "inspect", Workspace: "ws"})
	if err != nil || result.Output != "image received" {
		t.Fatalf("bounded binary attachment rejected: err=%v result=%#v", err, result)
	}
}
