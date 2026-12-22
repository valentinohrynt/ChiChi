package adk

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"app/services/agent/providers"

	adkmodel "google.golang.org/adk/model"
	"google.golang.org/genai"
)

func TestModelAdapterResponseValidation(t *testing.T) {
	adapter, err := NewModelAdapter(&fakeProvider{
		cfg: providers.Config{ID: "p", Type: providers.TypeOpenRouter, DisplayName: "p", Model: "fixed-model", Enabled: true},
	}, "fixed-model")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name     string
		resp     providers.Response
		wantKind providers.ErrorKind
		wantPart string
	}{
		{
			name:     "empty response",
			resp:     providers.Response{Provider: "openrouter", Model: "fixed-model", FinishReason: "stop"},
			wantKind: providers.ErrModelOutput,
			wantPart: "empty response",
		},
		{
			name: "truncated length response",
			resp: providers.Response{
				Provider: "openrouter", Model: "fixed-model", Content: "partial answer", FinishReason: "length",
			},
			wantKind: providers.ErrModelOutput,
			wantPart: "truncated",
		},
		{
			name: "truncated max tokens response",
			resp: providers.Response{
				Provider: "openrouter", Model: "fixed-model", Content: "partial answer", FinishReason: "MAX_TOKENS",
			},
			wantKind: providers.ErrModelOutput,
			wantPart: "truncated",
		},
		{
			name: "multiple tool calls",
			resp: providers.Response{
				Provider: "openrouter", Model: "fixed-model", FinishReason: "tool_calls",
				ToolCalls: []providers.ToolCall{
					{ID: "call-1", Name: "lookup", Arguments: json.RawMessage(`{"sku":"A"}`)},
					{ID: "call-2", Name: "respond", Arguments: json.RawMessage(`{"reply":"text"}`)},
				},
			},
			wantKind: providers.ErrModelOutput,
			wantPart: "multiple tool calls",
		},
		{
			name: "malformed tool arguments",
			resp: providers.Response{
				Provider: "openrouter", Model: "fixed-model", FinishReason: "tool_calls",
				ToolCalls: []providers.ToolCall{{ID: "call-1", Name: "lookup", Arguments: json.RawMessage(`{bad`)}},
			},
			wantKind: providers.ErrModelOutput,
			wantPart: "invalid tool arguments",
		},
		{
			name: "array tool arguments",
			resp: providers.Response{
				Provider: "openrouter", Model: "fixed-model", FinishReason: "tool_calls",
				ToolCalls: []providers.ToolCall{{ID: "call-1", Name: "lookup", Arguments: json.RawMessage(`["A"]`)}},
			},
			wantKind: providers.ErrModelOutput,
			wantPart: "invalid tool arguments",
		},
		{
			name: "missing tool name",
			resp: providers.Response{
				Provider: "openrouter", Model: "fixed-model", FinishReason: "tool_calls",
				ToolCalls: []providers.ToolCall{{ID: "call-1", Name: " ", Arguments: json.RawMessage(`{}`)}},
			},
			wantKind: providers.ErrModelOutput,
			wantPart: "invalid tool arguments",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := adapter.responseToADK(tc.resp)
			if err == nil {
				t.Fatal("expected response validation failure")
			}
			pe := providers.ClassifyError(err)
			if pe == nil || pe.Kind != tc.wantKind || !strings.Contains(pe.Message, tc.wantPart) {
				t.Fatalf("unexpected response validation error: err=%v classified=%#v", err, pe)
			}
			var raw *providers.ProviderError
			if errors.As(err, &raw) && raw.Kind == providers.ErrRateLimited {
				t.Fatalf("validation error misclassified as provider rate limit: %#v", raw)
			}
		})
	}

	t.Run("valid final response", func(t *testing.T) {
		resp, err := adapter.responseToADK(providers.Response{
			Provider: "openrouter", Model: "fixed-model", Content: "hello", FinishReason: "stop",
		})
		if err != nil || resp.Content == nil || len(resp.Content.Parts) != 1 || resp.Content.Parts[0].Text != "hello" {
			t.Fatalf("valid final response rejected: resp=%#v err=%v", resp, err)
		}
	})
	t.Run("valid tool call", func(t *testing.T) {
		resp, err := adapter.responseToADK(providers.Response{
			Provider: "openrouter", Model: "fixed-model", FinishReason: "tool_calls",
			ToolCalls: []providers.ToolCall{{ID: "call-1", Name: "lookup", Arguments: json.RawMessage(`{"sku":"A"}`)}},
		})
		if err != nil || resp.Content == nil || len(resp.Content.Parts) != 1 || resp.Content.Parts[0].FunctionCall == nil ||
			resp.Content.Parts[0].FunctionCall.Name != "lookup" || resp.Content.Parts[0].FunctionCall.ID != "call-1" ||
			resp.Content.Parts[0].FunctionCall.Args["sku"] != "A" {
			t.Fatalf("valid tool call rejected: resp=%#v err=%v", resp, err)
		}
	})
}

func TestModelAdapterPropagatesActualReturnedModelAndProvider(t *testing.T) {
	fp := &fakeProvider{
		cfg: providers.Config{ID: "openrouter-free", Type: providers.TypeOpenRouter, DisplayName: "OpenRouter", Model: "requested-model", Enabled: true},
		resp: providers.Response{
			Provider: "openrouter", Model: "returned-upstream-model:free", FinishReason: "stop", Content: "ok",
			Usage: providers.Usage{InputTokens: 5, OutputTokens: 2, HasReportedCost: true, ReportedCostUSD: 0},
		},
	}
	var observed []providers.RouteResult
	adapter, err := NewModelAdapterWithOptions(fp, "requested-model", ModelAdapterOptions{
		OnRouteResult: func(result providers.RouteResult) { observed = append(observed, result) },
	})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := adapter.responseToADK(providers.Response{Provider: "openrouter", Model: "requested-model", Content: "ok", FinishReason: "stop"})
	if err != nil || resp.ModelVersion != "requested-model" {
		t.Fatalf("response model identity missing: %#v %v", resp, err)
	}
	// Exercise the direct provider completion path to verify actual model metadata is retained.
	req := &adkmodel.LLMRequest{Contents: []*genai.Content{genai.NewContentFromText("hi", genai.RoleUser)}}
	for _, err := range adapter.GenerateContent(t.Context(), req, false) {
		if err != nil {
			t.Fatal(err)
		}
		break
	}
	if len(observed) != 1 || observed[0].Response.Model != "returned-upstream-model:free" ||
		len(observed[0].Attempts) != 1 || observed[0].Attempts[0].Model != "returned-upstream-model:free" {
		t.Fatalf("actual returned model identity not preserved: %#v", observed)
	}
}
