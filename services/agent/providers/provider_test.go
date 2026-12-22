package providers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func response(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestConfigValidationAndRedaction(t *testing.T) {
	valid := []Config{
		{ID: "openai", Type: TypeOpenAI, DisplayName: "OpenAI", Model: "gpt-5", APIKey: "secret", Enabled: true},
		{ID: "gemini", Type: TypeGemini, DisplayName: "Gemini", Model: "gemini-2.5-flash", APIKey: "secret", APIMode: "generate_content", Enabled: true},
		{ID: "router", Type: TypeOpenRouter, DisplayName: "Router", Model: "vendor/model:free", APIKey: "secret", Enabled: true},
		{ID: "local", Type: TypeOllama, DisplayName: "Local", Model: "llama3.2:latest", APIMode: "ollama_chat", Enabled: true},
		{ID: "custom", Type: TypeOpenAICompatible, DisplayName: "Custom", BaseURL: "http://127.0.0.1:8000/v1", Model: "model-a", Enabled: true},
	}
	for _, cfg := range valid {
		if err := cfg.Validate(); err != nil {
			t.Fatalf("%s rejected: %v", cfg.ID, err)
		}
		if public := cfg.Public(); public.APIKey != "" || public.HasKey != (cfg.APIKey != "") {
			t.Fatalf("secret not redacted: %#v", public)
		}
	}
	invalid := []Config{
		{ID: "Bad", Type: TypeOpenAI, DisplayName: "x", Model: "gpt-5", APIKey: "k"},
		{ID: "x", Type: TypeOpenAI, DisplayName: "x", Model: "gpt-5"},
		{ID: "x", Type: TypeOpenAICompatible, DisplayName: "x", Model: "m"},
		{ID: "x", Type: TypeOpenAICompatible, DisplayName: "x", Model: "m", BaseURL: "http://example.com/v1"},
		{ID: "x", Type: TypeOllama, DisplayName: "x", Model: "m", BaseURL: "http://192.168.1.2:11434"},
		{ID: "x", Type: TypeOpenAI, DisplayName: "x", Model: "m", APIKey: "k", TimeoutMS: 10},
		{ID: "x", Type: "unknown", DisplayName: "x", Model: "m", APIKey: "k"},
		{ID: "x", Type: TypeOpenAI, DisplayName: "x", Model: "gpt-5", APIKey: "k", APIMode: "responses"},
		{ID: "x", Type: TypeGemini, DisplayName: "x", Model: "gemini-2.5-flash", APIKey: "k", APIMode: "chat_completions"},
	}
	for i, cfg := range invalid {
		if err := cfg.Validate(); err == nil {
			t.Fatalf("invalid config %d accepted", i)
		}
	}
	for _, typ := range []Type{TypeOpenAI, TypeGemini, TypeOpenRouter, TypeOllama, TypeOpenAICompatible} {
		caps := CapabilitiesFor(Config{Type: typ})
		if caps.Streaming || caps.AudioInput {
			t.Fatalf("unimplemented capability advertised for %s: %#v", typ, caps)
		}
	}
}

func TestOpenAICompatibleCompleteAndStructuredOutput(t *testing.T) {
	var captured map[string]any
	cfg := Config{
		ID: "custom", Type: TypeOpenAICompatible, DisplayName: "Custom",
		BaseURL: "http://127.0.0.1:9000/v1", Model: "test-model", Enabled: true,
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != "http://127.0.0.1:9000/v1/chat/completions" || r.Header.Get("Authorization") != "" {
				t.Fatalf("unexpected request: %s", r.URL)
			}
			if err := json.NewDecoder(r.Body).Decode(&captured); err != nil {
				t.Fatal(err)
			}
			return response(200, `{"model":"test-model","choices":[{"finish_reason":"tool_calls","message":{"content":null,"tool_calls":[{"id":"call_1","type":"function","function":{"name":"lookup","arguments":"{\"sku\":\"A\"}"}}]}}],"usage":{"prompt_tokens":12,"completion_tokens":4,"prompt_tokens_details":{"cached_tokens":2}}}`), nil
		}),
	}
	provider, err := NewProvider(cfg)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := provider.Complete(context.Background(), Request{
		Messages:   []Message{{Role: "user", Content: "hello"}},
		Tools:      []ToolDefinition{{Name: "lookup", Parameters: json.RawMessage(`{"type":"object","properties":{"sku":{"type":"string"}}}`)}},
		ToolChoice: "required",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.ToolCalls) != 1 || resp.ToolCalls[0].Name != "lookup" || string(resp.ToolCalls[0].Arguments) != `{"sku":"A"}` {
		t.Fatalf("unexpected tool call: %#v", resp)
	}
	if resp.Usage.InputTokens != 12 || resp.Usage.OutputTokens != 4 || resp.Usage.CachedTokens != 2 {
		t.Fatalf("usage not preserved: %#v", resp.Usage)
	}
	if captured["tool_choice"] != "required" || captured["model"] != "test-model" {
		t.Fatalf("request body missing fields: %#v", captured)
	}
}

func TestOpenAIStructuredOutputRejectsInvalidJSON(t *testing.T) {
	cfg := Config{
		ID: "custom", Type: TypeOpenAICompatible, DisplayName: "Custom",
		BaseURL: "http://127.0.0.1:9000/v1", Model: "m", Enabled: true,
		Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return response(200, `{"choices":[{"finish_reason":"stop","message":{"content":"not json"}}]}`), nil
		}),
	}
	p, _ := NewProvider(cfg)
	_, err := p.Complete(context.Background(), Request{
		Messages: []Message{{Role: "user", Content: "json"}}, ResponseSchema: json.RawMessage(`{"type":"object"}`),
	})
	if ClassifyError(err).Kind != ErrModelOutput {
		t.Fatalf("wanted model output error, got %v", err)
	}
}

func TestGeminiCompleteAndRefusal(t *testing.T) {
	calls := 0
	cfg := Config{
		ID: "gemini", Type: TypeGemini, DisplayName: "Gemini", Model: "gemini-2.5-flash",
		APIKey: "test-key", Enabled: true,
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.Header.Get("x-goog-api-key") != "test-key" || !strings.Contains(r.URL.Path, "/models/gemini-2.5-flash:generateContent") {
				t.Fatalf("unexpected Gemini request: %s", r.URL)
			}
			if calls == 1 {
				return response(200, `{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"ok"}]}}],"usageMetadata":{"promptTokenCount":3,"candidatesTokenCount":2}}`), nil
			}
			return response(200, `{"promptFeedback":{"blockReason":"SAFETY"}}`), nil
		}),
	}
	p, err := NewProvider(cfg)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := p.Complete(context.Background(), Request{Messages: []Message{{Role: "user", Content: "hi"}}})
	if err != nil || resp.Content != "ok" || resp.Usage.InputTokens != 3 {
		t.Fatalf("response: %#v, %v", resp, err)
	}
	_, err = p.Complete(context.Background(), Request{Messages: []Message{{Role: "user", Content: "blocked"}}})
	if ClassifyError(err).Kind != ErrModelRefusal {
		t.Fatalf("wanted refusal, got %v", err)
	}
}

func TestGeminiMessageConversion(t *testing.T) {
	system, contents, err := geminiContents([]Message{
		{Role: "system", Content: "policy"},
		{Role: "user", Content: "hello"},
		{Role: "assistant", ToolCalls: []ToolCall{{ID: "1", Name: "lookup", Arguments: json.RawMessage(`{"sku":"A"}`)}}},
		{Role: "tool", Name: "lookup", Content: `{"stock":2}`},
	})
	if err != nil || system != "policy" || len(contents) != 3 {
		t.Fatalf("conversion failed: %q %#v %v", system, contents, err)
	}
}

func TestGeminiToolSchemaStripsUnsupportedKeywords(t *testing.T) {
	var sent map[string]any
	cfg := Config{
		ID: "gemini", Type: TypeGemini, DisplayName: "Gemini", Model: "gemini-2.5-flash",
		APIKey: "test-key", Enabled: true,
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if err := json.NewDecoder(r.Body).Decode(&sent); err != nil {
				t.Fatal(err)
			}
			return response(200, `{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"ok"}]}}]}`), nil
		}),
	}
	p, err := NewProvider(cfg)
	if err != nil {
		t.Fatal(err)
	}
	_, err = p.Complete(context.Background(), Request{
		Messages: []Message{{Role: "user", Content: "hi"}},
		Tools: []ToolDefinition{{
			Name:        "probe",
			Description: "Check",
			Parameters:  json.RawMessage(`{"type":"object","properties":{"value":{"type":"string"}},"required":["value"],"additionalProperties":false,"$schema":"https://json-schema.org/draft/2020-12/schema"}`),
		}},
		ToolChoice: "required",
	})
	if err != nil {
		t.Fatal(err)
	}
	params := sent["tools"].([]any)[0].(map[string]any)["functionDeclarations"].([]any)[0].(map[string]any)["parameters"].(map[string]any)
	if _, ok := params["additionalProperties"]; ok {
		t.Fatal("additionalProperties was forwarded to Gemini")
	}
	if _, ok := params["$schema"]; ok {
		t.Fatal("$schema was forwarded to Gemini")
	}
	props, ok := params["properties"].(map[string]any)
	if !ok || props["value"] == nil {
		t.Fatalf("properties not preserved: %#v", params)
	}
	nullable := map[string]any{"type": "object", "properties": map[string]any{"slot": map[string]any{"type": []any{"string", "null"}}}, "required": []any{"slot"}, "additionalProperties": false}
	cleaned := geminiSchema(nullable).(map[string]any)
	slot := cleaned["properties"].(map[string]any)["slot"].(map[string]any)
	if slot["type"] != "string" || slot["nullable"] != true {
		t.Fatalf("nullable type not converted: %#v", slot)
	}
}

type fakeProvider struct {
	cfg      Config
	caps     Capabilities
	complete func(context.Context, Request) (Response, error)
	calls    int
}

func (f *fakeProvider) Config() Config             { return f.cfg }
func (f *fakeProvider) Capabilities() Capabilities { return f.caps }
func (f *fakeProvider) Complete(ctx context.Context, req Request) (Response, error) {
	f.calls++
	return f.complete(ctx, req)
}

func testConfig(id string) Config {
	return Config{ID: id, Type: TypeOpenAICompatible, DisplayName: id, BaseURL: "https://example.com/v1", Model: "m", Enabled: true}
}

func TestRouterFallbackAndFailoverPolicy(t *testing.T) {
	lookup := NewInMemoryLookup()
	primaryCalls, fallbackCalls := 0, 0
	primary := &fakeProvider{cfg: testConfig("primary"), caps: Capabilities{Chat: true, ToolCalling: true}, complete: func(context.Context, Request) (Response, error) {
		primaryCalls++
		return Response{}, &ProviderError{Kind: ErrRateLimited, Status: 429, Message: "busy"}
	}}
	fallback := &fakeProvider{cfg: testConfig("fallback"), caps: Capabilities{Chat: true, ToolCalling: true}, complete: func(context.Context, Request) (Response, error) {
		fallbackCalls++
		return Response{Provider: "fallback", Model: "m", Content: "ok", Usage: Usage{InputTokens: 10, OutputTokens: 5}}, nil
	}}
	lookup.Put(primary)
	lookup.Put(fallback)
	router := NewRouter(lookup)
	router.Sleep = func(context.Context, time.Duration) error { return nil }
	route := Route{Primary: "primary", Fallbacks: []string{"fallback"}, MaxAttempts: 3, InputCostPerMillion: 1, OutputCostPerMillion: 2}
	result, err := router.Complete(context.Background(), route, Request{Messages: []Message{{Role: "user", Content: "hi"}}, Tools: []ToolDefinition{{Name: "t", Parameters: json.RawMessage(`{}`)}}})
	if err != nil || result.Response.Content != "ok" || result.UsedProviderID != "fallback" || !result.FallbackUsed {
		t.Fatalf("result %#v err %v", result, err)
	}
	if primaryCalls != 1 || fallbackCalls != 1 || len(result.Attempts) != 2 || result.Attempts[0].ErrorKind != ErrRateLimited || !result.Attempts[1].Success {
		t.Fatalf("trace %#v calls %d/%d", result.Attempts, primaryCalls, fallbackCalls)
	}
	if result.CostMicroUSD != 20 || !result.Attempts[1].Estimated {
		t.Fatalf("cost %#v", result.Attempts[1])
	}
}

func TestRouterDoesNotFallbackForNonRetryableErrors(t *testing.T) {
	for _, kind := range []ErrorKind{ErrInvalidCredentials, ErrPermission, ErrInvalidRequest, ErrModelRefusal, ErrInvalidToolArgs, ErrModelOutput, ErrValidation} {
		t.Run(string(kind), func(t *testing.T) {
			lookup := NewInMemoryLookup()
			primary := &fakeProvider{cfg: testConfig("primary"), caps: Capabilities{Chat: true}, complete: func(context.Context, Request) (Response, error) {
				return Response{}, &ProviderError{Kind: kind, Message: "stop"}
			}}
			fallback := &fakeProvider{cfg: testConfig("fallback"), caps: Capabilities{Chat: true}, complete: func(context.Context, Request) (Response, error) {
				t.Fatal("fallback called for non-retryable error")
				return Response{}, nil
			}}
			lookup.Put(primary)
			lookup.Put(fallback)
			_, err := NewRouter(lookup).Complete(context.Background(), Route{Primary: "primary", Fallbacks: []string{"fallback"}}, Request{Messages: []Message{{Role: "user", Content: "hi"}}})
			if ClassifyError(err).Kind != kind || fallback.calls != 0 {
				t.Fatalf("err=%v fallback=%d", err, fallback.calls)
			}
		})
	}
}

func TestRouterRetriesTransientAndSkipsIncompatibleFallback(t *testing.T) {
	lookup := NewInMemoryLookup()
	primary := &fakeProvider{cfg: testConfig("primary"), caps: Capabilities{Chat: true}, complete: func(context.Context, Request) (Response, error) {
		return Response{}, &ProviderError{Kind: ErrTimeout, Message: "timeout"}
	}}
	// Disabled provider capability: no structured output support, so skipped.
	noSchema := &fakeProvider{cfg: testConfig("no-schema"), caps: Capabilities{Chat: true}, complete: func(context.Context, Request) (Response, error) {
		t.Fatal("incompatible provider called")
		return Response{}, nil
	}}
	good := &fakeProvider{cfg: testConfig("good"), caps: Capabilities{Chat: true, StructuredOutput: true}, complete: func(context.Context, Request) (Response, error) {
		return Response{Content: `{"ok":true}`}, nil
	}}
	lookup.Put(primary)
	lookup.Put(noSchema)
	lookup.Put(good)
	router := NewRouter(lookup)
	router.Sleep = func(context.Context, time.Duration) error { return nil }
	route := Route{Primary: "primary", Fallbacks: []string{"no-schema", "good"}, MaxAttempts: 3}
	res, err := router.Complete(context.Background(), route, Request{Messages: []Message{{Role: "user", Content: "hi"}}, ResponseSchema: json.RawMessage(`{"type":"object"}`)})
	if err != nil || res.UsedProviderID != "good" || noSchema.calls != 0 {
		t.Fatalf("result %#v err %v", res, err)
	}
	if !errors.Is(err, nil) {
		t.Fatal(err)
	}
}

func TestRouterTimeoutAndBudget(t *testing.T) {
	lookup := NewInMemoryLookup()
	slow := &fakeProvider{cfg: testConfig("slow"), caps: Capabilities{Chat: true}, complete: func(ctx context.Context, _ Request) (Response, error) {
		<-ctx.Done()
		return Response{}, ctx.Err()
	}}
	lookup.Put(slow)
	route := Route{Primary: "slow", TotalTimeoutMS: 120}
	_, err := NewRouter(lookup).Complete(context.Background(), route, Request{Messages: []Message{{Role: "user", Content: "hi"}}})
	if ClassifyError(err).Kind != ErrTimeout {
		t.Fatalf("expected timeout, got %v", err)
	}
	expensive := &fakeProvider{cfg: testConfig("expensive"), caps: Capabilities{Chat: true}, complete: func(context.Context, Request) (Response, error) {
		return Response{Content: "ok", Usage: Usage{InputTokens: 1000, OutputTokens: 1000, ReportedCostUSD: 0.5, HasReportedCost: true}}, nil
	}}
	lookup.Put(expensive)
	_, err = NewRouter(lookup).Complete(context.Background(), Route{Primary: "expensive", MaxCostMicroUSD: 1000}, Request{Messages: []Message{{Role: "user", Content: "hi"}}})
	if !errors.Is(err, ErrBudgetExceeded) {
		t.Fatalf("expected budget error, got %v", err)
	}
}

func TestOpenAIErrorClassification(t *testing.T) {
	for status, kind := range map[int]ErrorKind{401: ErrInvalidCredentials, 403: ErrPermission, 429: ErrRateLimited, 500: ErrServer, 503: ErrServer, 400: ErrInvalidRequest} {
		cfg := Config{
			ID: "custom", Type: TypeOpenAICompatible, DisplayName: "Custom", BaseURL: "http://127.0.0.1:9000/v1", Model: "m", Enabled: true,
			Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				return response(status, `{"error":{"message":"failed"}}`), nil
			}),
		}
		p, _ := NewProvider(cfg)
		_, err := p.Complete(context.Background(), Request{Messages: []Message{{Role: "user", Content: "hi"}}})
		if pe := ClassifyError(err); pe.Kind != kind || (kind == ErrInvalidCredentials && pe.Retryable()) {
			t.Fatalf("status %d: %#v", status, pe)
		}
	}
}

func TestCancellationIsClassifiedNonRetryableAndDoesNotFallback(t *testing.T) {
	if pe := ClassifyError(context.Canceled); pe.Kind != ErrCancelled || pe.Retryable() {
		t.Fatalf("cancellation classification: %#v", pe)
	}
	lookup := NewInMemoryLookup()
	primary := &fakeProvider{cfg: testConfig("primary"), caps: Capabilities{Chat: true}, complete: func(context.Context, Request) (Response, error) {
		return Response{}, context.Canceled
	}}
	fallback := &fakeProvider{cfg: testConfig("fallback"), caps: Capabilities{Chat: true}, complete: func(context.Context, Request) (Response, error) {
		t.Fatal("fallback called after cancellation")
		return Response{}, nil
	}}
	lookup.Put(primary)
	lookup.Put(fallback)
	_, err := NewRouter(lookup).Complete(context.Background(), Route{Primary: "primary", Fallbacks: []string{"fallback"}, MaxAttempts: 2}, Request{Messages: []Message{{Role: "user", Content: "hi"}}})
	if ClassifyError(err).Kind != ErrCancelled || fallback.calls != 0 {
		t.Fatalf("cancelled provider failed over: err=%v fallbackCalls=%d", err, fallback.calls)
	}
	cfg := Config{
		ID: "custom", Type: TypeOpenAICompatible, DisplayName: "Custom", BaseURL: "http://127.0.0.1:9000/v1",
		Model: "m", Enabled: true,
		Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return nil, context.Canceled
		}),
	}
	provider, _ := NewProvider(cfg)
	_, err = provider.Complete(context.Background(), Request{Messages: []Message{{Role: "user", Content: "hi"}}})
	if ClassifyError(err).Kind != ErrCancelled {
		t.Fatalf("OpenAI-compatible cancellation kind: %#v", ClassifyError(err))
	}
}
