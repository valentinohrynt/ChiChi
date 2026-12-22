package adk

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	agentcontext "app/services/agent/context"
	"app/services/agent/providers"
	agentruntime "app/services/agent/runtime"
	"app/services/agent/tokenizer"

	adksession "google.golang.org/adk/session"
)

type p4ProviderTransport func(*http.Request) (*http.Response, error)

func (f p4ProviderTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func p4HTTPResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status, Header: make(http.Header),
		Body: io.NopCloser(strings.NewReader(body)),
	}
}

func TestPhase4ProviderMatrixThroughADKModelAdapter(t *testing.T) {
	cases := []struct {
		name        string
		config      providers.Config
		expectPath  string
		expectAuth  string
		expectKey   string
		expectModel string
	}{
		{
			name: "openai",
			config: providers.Config{
				ID: "p4-openai", Type: providers.TypeOpenAI, DisplayName: "OpenAI",
				Model: "gpt-4o-mini", APIKey: "openai-p4-secret", Enabled: true,
			},
			expectPath: "/v1/chat/completions", expectAuth: "Bearer openai-p4-secret", expectModel: "gpt-4o-mini",
		},
		{
			name: "gemini",
			config: providers.Config{
				ID: "p4-gemini", Type: providers.TypeGemini, DisplayName: "Gemini",
				Model: "gemini-2.5-flash", APIKey: "gemini-p4-secret", Enabled: true,
			},
			expectPath: "/v1beta/models/gemini-2.5-flash:generateContent", expectKey: "gemini-p4-secret", expectModel: "gemini-2.5-flash",
		},
		{
			name: "openrouter",
			config: providers.Config{
				ID: "p4-openrouter", Type: providers.TypeOpenRouter, DisplayName: "OpenRouter",
				Model: "vendor/model:free", APIKey: "openrouter-p4-secret", Enabled: true,
			},
			expectPath: "/api/v1/chat/completions", expectAuth: "Bearer openrouter-p4-secret", expectModel: "vendor/model:free",
		},
		{
			name: "ollama",
			config: providers.Config{
				ID: "p4-ollama", Type: providers.TypeOllama, DisplayName: "Ollama",
				Model: "llama3.2:latest", APIMode: "ollama_chat", Enabled: true,
			},
			expectPath: "/v1/chat/completions", expectModel: "llama3.2:latest",
		},
		{
			name: "openai_compatible",
			config: providers.Config{
				ID: "p4-compatible", Type: providers.TypeOpenAICompatible, DisplayName: "Compatible",
				BaseURL: "https://compat.example/v1", Model: "compatible-model", APIKey: "compat-p4-secret", Enabled: true,
			},
			expectPath: "/v1/chat/completions", expectAuth: "Bearer compat-p4-secret", expectModel: "compatible-model",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			var calls atomic.Int64
			var sawSystem, sawUser, sawTools, sawToolResult, sawAuth, sawPath bool
			transport := p4ProviderTransport(func(r *http.Request) (*http.Response, error) {
				index := calls.Add(1) - 1
				rawBody, err := io.ReadAll(r.Body)
				if err != nil {
					t.Fatalf("read provider request: %v", err)
				}
				var body map[string]any
				if err := json.Unmarshal(rawBody, &body); err != nil {
					t.Fatalf("decode provider request: %v", err)
				}
				mu.Lock()
				sawPath = r.URL.Path == tc.expectPath
				sawAuth = r.Header.Get("Authorization") == tc.expectAuth && r.Header.Get("x-goog-api-key") == tc.expectKey
				mu.Unlock()
				if tc.config.Type == providers.TypeGemini {
					if !strings.Contains(string(rawBody), `"systemInstruction"`) || !strings.Contains(string(rawBody), "p4 trusted instruction") {
						t.Errorf("Gemini system instruction missing: %s", rawBody)
					}
					if !strings.Contains(string(rawBody), "hello p4 provider") {
						t.Errorf("Gemini user content missing: %s", rawBody)
					}
					if !strings.Contains(string(rawBody), `"functionDeclarations"`) || !strings.Contains(string(rawBody), `"lookup"`) || !strings.Contains(string(rawBody), `"respond"`) {
						t.Errorf("Gemini tool declarations missing: %s", rawBody)
					}
					mu.Lock()
					sawSystem, sawUser, sawTools = true, true, true
					mu.Unlock()
					if strings.Contains(string(rawBody), `"functionResponse"`) {
						if !strings.Contains(string(rawBody), "tool-ok") {
							t.Errorf("Gemini function response missing tool result: %s", rawBody)
						}
						mu.Lock()
						sawToolResult = true
						mu.Unlock()
						return p4HTTPResponse(200, `{"candidates":[{"finishReason":"STOP","content":{"parts":[{"functionCall":{"name":"respond","args":{"reply":"gemini adk answer"}}}]}}],"usageMetadata":{"promptTokenCount":5,"candidatesTokenCount":2}}`), nil
					}
					return p4HTTPResponse(200, `{"candidates":[{"finishReason":"STOP","content":{"parts":[{"functionCall":{"name":"lookup","args":{"value":"p4"}}}]}}],"usageMetadata":{"promptTokenCount":7,"candidatesTokenCount":3}}`), nil
				}
				messages, _ := body["messages"].([]any)
				tools, _ := body["tools"].([]any)
				for _, raw := range messages {
					msg, _ := raw.(map[string]any)
					role, _ := msg["role"].(string)
					content, _ := msg["content"].(string)
					switch role {
					case "system":
						if strings.Contains(content, "p4 trusted instruction") {
							mu.Lock()
							sawSystem = true
							mu.Unlock()
						}
					case "user":
						if strings.Contains(content, "hello p4 provider") {
							mu.Lock()
							sawUser = true
							mu.Unlock()
						}
					case "tool":
						if strings.Contains(content, "tool-ok") {
							mu.Lock()
							sawToolResult = true
							mu.Unlock()
						}
					}
				}
				if len(tools) >= 2 && strings.Contains(string(rawBody), `"lookup"`) && strings.Contains(string(rawBody), `"respond"`) {
					mu.Lock()
					sawTools = true
					mu.Unlock()
				}
				if index == 1 {
					return p4HTTPResponse(200, `{"model":"`+tc.expectModel+`","choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","content":null,"tool_calls":[{"id":"p4-call-respond","type":"function","function":{"name":"respond","arguments":"{\"reply\":\"provider adk answer\"}"}}]}}],"usage":{"prompt_tokens":5,"completion_tokens":2}}`), nil
				}
				return p4HTTPResponse(200, `{"model":"`+tc.expectModel+`","choices":[{"finish_reason":"tool_calls","message":{"role":"assistant","content":null,"tool_calls":[{"id":"p4-call-lookup","type":"function","function":{"name":"lookup","arguments":"{\"value\":\"p4\"}"}}]}}],"usage":{"prompt_tokens":7,"completion_tokens":3}}`), nil
			})
			cfg := tc.config
			cfg.Transport = transport
			provider, err := providers.NewProvider(cfg)
			if err != nil {
				t.Fatalf("provider config: %v", err)
			}
			var observed []providers.RouteResult
			adapter, err := NewModelAdapterWithOptions(provider, cfg.Model, ModelAdapterOptions{
				Counter:           tokenizer.Resolve(string(cfg.Type), cfg.Model).Counter,
				InputLimit:        4000,
				MaxRequestBytes:   256 * 1024,
				MaxOutputTokens:   512,
				RequireToolChoice: true,
				DisplayName:       cfg.Model,
				OnRouteResult: func(result providers.RouteResult) {
					observed = append(observed, result)
				},
			})
			if err != nil {
				t.Fatalf("model adapter: %v", err)
			}
			var lookupCalls, respondCalls atomic.Int64
			plan := &Plan{
				AppName: "chichi", AgentName: "p4_provider", Description: "Provider matrix",
				Instruction: "p4 trusted instruction", Model: adapter, RequireTerminal: true,
				Budget: agentcontext.DefaultBudget(), InputLimit: 4000, MaxRequestBytes: 256 * 1024,
				Tools: []ToolSpec{
					{
						Name: "lookup", Description: "Lookup a value",
						Parameters: map[string]any{"type": "object", "properties": map[string]any{"value": map[string]any{"type": "string"}}, "required": []string{"value"}},
						Handler: func(_ context.Context, call ToolCall) (map[string]any, error) {
							lookupCalls.Add(1)
							return map[string]any{"status": "tool-ok", "value": call.Arguments["value"]}, nil
						},
					},
					{
						Name: "respond", Description: "Return final response",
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
			native := NewNative(adksession.InMemoryService(), func(context.Context, agentruntime.RunInput) (*Plan, error) {
				return plan, nil
			})
			result, err := native.Run(context.Background(), agentruntime.RunInput{
				Workspace: "default", ConversationID: "p4-provider-" + tc.name, RunID: "p4-run-" + tc.name, Input: "hello p4 provider",
			})
			if err != nil || result.Status != agentruntime.StatusCompleted {
				t.Fatalf("ADK provider run: err=%v result=%#v", err, result)
			}
			expectedOutput := "provider adk answer"
			if tc.config.Type == providers.TypeGemini {
				expectedOutput = "gemini adk answer"
			}
			if result.Output != expectedOutput || result.Runtime != "google_adk" || result.Metadata["adk_orchestrator"] != "google.golang.org/adk/runner" {
				t.Fatalf("ADK provider result: %#v", result)
			}
			if lookupCalls.Load() != 1 || respondCalls.Load() != 1 || calls.Load() != 2 {
				t.Fatalf("ADK tool/model calls lookup=%d respond=%d provider=%d", lookupCalls.Load(), respondCalls.Load(), calls.Load())
			}
			if result.Usage.InputTokens != 12 || result.Usage.OutputTokens != 5 {
				t.Fatalf("usage metadata not propagated: %#v", result.Usage)
			}
			mu.Lock()
			if !sawPath || !sawAuth || !sawSystem || !sawUser || !sawTools || !sawToolResult {
				mu.Unlock()
				t.Fatalf("provider compatibility evidence missing path=%v auth=%v system=%v user=%v tools=%v toolResult=%v", sawPath, sawAuth, sawSystem, sawUser, sawTools, sawToolResult)
			}
			mu.Unlock()
			if len(observed) != 2 || !observed[0].Attempts[0].Success || !observed[1].Attempts[0].Success {
				t.Fatalf("model adapter route observations: %#v", observed)
			}
		})
	}
}
