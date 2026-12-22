package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"

	"app/services/acceptancebudget"
)

const maxProviderResponse = 4 * 1024 * 1024

type openAIProvider struct {
	cfg  Config
	caps Capabilities
}

// NewOpenAI builds a chat-completions adapter. It is used for OpenAI,
// OpenRouter, Ollama's OpenAI-compatible endpoint and custom gateways.
func NewOpenAI(cfg Config) (Provider, error) {
	if cfg.Type != TypeOpenAI && cfg.Type != TypeOpenRouter && cfg.Type != TypeOllama && cfg.Type != TypeOpenAICompatible {
		return nil, errors.New("invalid OpenAI-compatible provider type")
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &openAIProvider{cfg: cfg, caps: CapabilitiesFor(cfg)}, nil
}

func (p *openAIProvider) Config() Config             { return p.cfg }
func (p *openAIProvider) Capabilities() Capabilities { return p.caps }

func (p *openAIProvider) endpoint(suffix string) (string, error) {
	base := strings.TrimRight(p.cfg.baseURL(), "/")
	if base == "" {
		return "", errors.New("provider endpoint unavailable")
	}
	u, err := url.Parse(base)
	if err != nil {
		return "", errors.New("invalid provider endpoint")
	}
	path := strings.TrimRight(u.Path, "/")
	if strings.HasSuffix(path, "/chat/completions") || strings.HasSuffix(path, "/embeddings") {
		if suffix == "embeddings" && strings.HasSuffix(path, "/chat/completions") {
			path = strings.TrimSuffix(path, "/chat/completions") + "/embeddings"
		}
	} else if suffix == "chat/completions" {
		if !strings.HasSuffix(path, "/v1") && !strings.Contains(path, "/v1/") && path == "" {
			path += "/v1"
		}
		path += "/chat/completions"
	} else if suffix == "embeddings" {
		if path == "" {
			path = "/v1"
		}
		path += "/embeddings"
	}
	u.Path = path
	return u.String(), nil
}

func (p *openAIProvider) Complete(ctx context.Context, req Request) (Response, error) {
	if !p.caps.Chat {
		return Response{}, &ProviderError{Kind: ErrUnsupported, Provider: string(p.cfg.Type), Model: p.model(req), Message: "chat unsupported"}
	}
	if len(req.Messages) == 0 {
		return Response{}, &ProviderError{Kind: ErrInvalidRequest, Provider: string(p.cfg.Type), Model: p.model(req), Message: "messages required"}
	}
	if req.Stream {
		return Response{}, &ProviderError{Kind: ErrUnsupported, Provider: string(p.cfg.Type), Model: p.model(req), Message: "streaming not implemented in non-streaming adapter"}
	}
	model := p.model(req)
	if !modelPattern.MatchString(model) {
		return Response{}, &ProviderError{Kind: ErrInvalidRequest, Provider: string(p.cfg.Type), Model: model, Message: "invalid model"}
	}
	body := map[string]any{"model": model, "stream": false}
	messages := make([]any, 0, len(req.Messages))
	for _, m := range req.Messages {
		msg := map[string]any{"role": m.Role}
		if len(m.Images) > 0 {
			parts := []any{}
			if m.Content != "" {
				parts = append(parts, map[string]any{"type": "text", "text": m.Content})
			}
			for _, image := range m.Images {
				uri := image.URL
				if uri == "" {
					uri = "data:" + image.MIME + ";base64," + image.Base64
				}
				item := map[string]any{"url": uri}
				if image.Detail != "" {
					item["detail"] = image.Detail
				}
				parts = append(parts, map[string]any{"type": "image_url", "image_url": item})
			}
			msg["content"] = parts
		} else {
			msg["content"] = m.Content
		}
		if m.Name != "" {
			msg["name"] = m.Name
		}
		if m.ToolCallID != "" {
			msg["tool_call_id"] = m.ToolCallID
		}
		if len(m.ToolCalls) > 0 {
			calls := make([]any, 0, len(m.ToolCalls))
			for _, call := range m.ToolCalls {
				calls = append(calls, map[string]any{
					"id": call.ID, "type": "function",
					"function": map[string]any{"name": call.Name, "arguments": string(call.Arguments)},
				})
			}
			msg["tool_calls"] = calls
		}
		messages = append(messages, msg)
	}
	body["messages"] = messages
	if len(req.Tools) > 0 {
		if !p.caps.ToolCalling {
			return Response{}, &ProviderError{Kind: ErrUnsupported, Provider: string(p.cfg.Type), Model: model, Message: "tool calling unsupported"}
		}
		tools := make([]any, 0, len(req.Tools))
		for _, tool := range req.Tools {
			var params any
			if len(tool.Parameters) > 0 {
				if err := json.Unmarshal(tool.Parameters, &params); err != nil {
					return Response{}, &ProviderError{Kind: ErrInvalidRequest, Provider: string(p.cfg.Type), Model: model, Message: "invalid tool schema"}
				}
			}
			tools = append(tools, map[string]any{
				"type":     "function",
				"function": map[string]any{"name": tool.Name, "description": tool.Description, "parameters": params},
			})
		}
		body["tools"] = tools
		if req.ToolChoice != "" {
			switch req.ToolChoice {
			case "required", "auto", "none":
				body["tool_choice"] = req.ToolChoice
			default:
				body["tool_choice"] = map[string]any{"type": "function", "function": map[string]any{"name": req.ToolChoice}}
			}
		}
		body["parallel_tool_calls"] = false
	}
	if len(req.ResponseSchema) > 0 {
		if !p.caps.StructuredOutput {
			return Response{}, &ProviderError{Kind: ErrUnsupported, Provider: string(p.cfg.Type), Model: model, Message: "structured output unsupported"}
		}
		var schema any
		if err := json.Unmarshal(req.ResponseSchema, &schema); err != nil {
			return Response{}, &ProviderError{Kind: ErrInvalidRequest, Provider: string(p.cfg.Type), Model: model, Message: "invalid response schema"}
		}
		body["response_format"] = map[string]any{"type": "json_schema", "json_schema": map[string]any{"name": "chichi_response", "strict": true, "schema": schema}}
	}
	if req.MaxTokens > 0 {
		body["max_tokens"] = req.MaxTokens
	}
	if req.Temperature != nil {
		body["temperature"] = *req.Temperature
	}
	raw, err := p.do(ctx, "chat/completions", body, model)
	if err != nil {
		return Response{}, err
	}
	return parseOpenAIResponse(p.cfg, model, raw, len(req.ResponseSchema) > 0)
}

func (p *openAIProvider) model(req Request) string {
	if strings.TrimSpace(req.Model) != "" {
		return strings.TrimSpace(req.Model)
	}
	return p.cfg.Model
}

func (p *openAIProvider) do(ctx context.Context, suffix string, body any, model string) ([]byte, error) {
	endpoint, err := p.endpoint(suffix)
	if err != nil {
		return nil, &ProviderError{Kind: ErrInvalidRequest, Provider: string(p.cfg.Type), Model: model, Message: err.Error()}
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, &ProviderError{Kind: ErrInvalidRequest, Provider: string(p.cfg.Type), Model: model, Message: "invalid request JSON", Cause: err}
	}
	callCtx, cancel := context.WithTimeout(ctx, p.cfg.Timeout())
	defer cancel()
	req, err := http.NewRequestWithContext(callCtx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, &ProviderError{Kind: ErrInvalidRequest, Provider: string(p.cfg.Type), Model: model, Message: "invalid provider request", Cause: err}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if p.cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.cfg.APIKey)
	}
	var reservation acceptancebudget.Reservation
	if suffix == "chat/completions" {
		reservation, err = acceptancebudget.Reserve(ctx, string(p.cfg.Type), model, "chat_completions")
		if err != nil {
			return nil, budgetGuardError(err, string(p.cfg.Type), model)
		}
	}
	completeBudget := func(resultClass string, status int, timedOut bool) {
		if reservation.Active {
			_ = acceptancebudget.Complete(ctx, reservation, resultClass, status, timedOut)
		}
	}
	client := &http.Client{
		Timeout:   p.cfg.Timeout(),
		Transport: p.cfg.Transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("provider redirects are not allowed")
		},
	}
	res, err := client.Do(req)
	if err != nil {
		kind := ErrUnavailable
		message := "provider request failed"
		resultClass := "transport_error"
		timedOut := false
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(callCtx.Err(), context.DeadlineExceeded) {
			kind = ErrTimeout
			resultClass = "timeout"
			timedOut = true
		} else if errors.Is(err, context.Canceled) || errors.Is(callCtx.Err(), context.Canceled) {
			kind = ErrCancelled
			message = "provider request cancelled"
			resultClass = "cancelled"
		}
		completeBudget(resultClass, 0, timedOut)
		return nil, &ProviderError{Kind: kind, Provider: string(p.cfg.Type), Model: model, Message: message, Cause: err}
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxProviderResponse+1))
	if err != nil || len(raw) > maxProviderResponse {
		completeBudget("response_unreadable", res.StatusCode, false)
		return nil, &ProviderError{Kind: ErrUnavailable, Provider: string(p.cfg.Type), Model: model, Message: "provider response unreadable or too large", Cause: err}
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		completeBudget("http_error", res.StatusCode, false)
		pe := classifyStatus(string(p.cfg.Type), model, res.StatusCode)
		var bodyErr struct {
			Error struct {
				Message string `json:"message"`
				Code    any    `json:"code"`
			} `json:"error"`
		}
		if json.Unmarshal(raw, &bodyErr) == nil && bodyErr.Error.Message != "" && len(bodyErr.Error.Message) <= 300 {
			pe.Message = bodyErr.Error.Message
		}
		return nil, pe
	}
	completeBudget("completed", res.StatusCode, false)
	return raw, nil
}

func budgetGuardError(err error, provider, model string) *ProviderError {
	if errors.Is(err, acceptancebudget.ErrExhausted) {
		return &ProviderError{Kind: ErrBudgetExhausted, Provider: provider, Model: model, Message: err.Error()}
	}
	if errors.Is(err, acceptancebudget.ErrInvalidConfig) {
		return &ProviderError{Kind: ErrInvalidRequest, Provider: provider, Model: model, Message: "acceptance model-request budget configuration invalid"}
	}
	return &ProviderError{Kind: ErrInvalidRequest, Provider: provider, Model: model, Message: "acceptance model-request budget guard unavailable"}
}

func parseOpenAIResponse(cfg Config, model string, raw []byte, structured bool) (Response, error) {
	var parsed struct {
		Model   string `json:"model"`
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content   json.RawMessage `json:"content"`
				Refusal   json.RawMessage `json:"refusal"`
				ToolCalls []struct {
					ID       string `json:"id"`
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens        int64 `json:"prompt_tokens"`
			CompletionTokens    int64 `json:"completion_tokens"`
			PromptTokensDetails struct {
				CachedTokens int64 `json:"cached_tokens"`
			} `json:"prompt_tokens_details"`
			Cost *float64 `json:"cost"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return Response{}, &ProviderError{Kind: ErrUnavailable, Provider: string(cfg.Type), Model: model, Message: "invalid provider response", Cause: err}
	}
	if len(parsed.Choices) != 1 {
		return Response{}, &ProviderError{Kind: ErrUnavailable, Provider: string(cfg.Type), Model: model, Message: "unexpected provider response shape"}
	}
	choice := parsed.Choices[0]
	if choice.FinishReason == "content_filter" || (len(choice.Message.Refusal) > 0 && string(choice.Message.Refusal) != "null" && string(choice.Message.Refusal) != `""`) {
		return Response{}, &ProviderError{Kind: ErrModelRefusal, Provider: string(cfg.Type), Model: model, Message: "model refused the request"}
	}
	content := ""
	if len(choice.Message.Content) > 0 && string(choice.Message.Content) != "null" {
		if err := json.Unmarshal(choice.Message.Content, &content); err != nil {
			var parts []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			}
			if json.Unmarshal(choice.Message.Content, &parts) != nil {
				return Response{}, &ProviderError{Kind: ErrUnavailable, Provider: string(cfg.Type), Model: model, Message: "invalid message content"}
			}
			var b strings.Builder
			for _, part := range parts {
				b.WriteString(part.Text)
			}
			content = b.String()
		}
	}
	out := Response{
		Provider: string(cfg.Type), Model: model, Content: content,
		FinishReason: choice.FinishReason, Raw: append(json.RawMessage(nil), raw...),
	}
	if parsed.Model != "" {
		out.Model = parsed.Model
	}
	for _, call := range choice.Message.ToolCalls {
		if call.ID == "" || call.Function.Name == "" || len(call.Function.Arguments) > 32000 || !json.Valid([]byte(call.Function.Arguments)) {
			return Response{}, &ProviderError{Kind: ErrModelOutput, Provider: string(cfg.Type), Model: model, Message: "invalid tool call from model"}
		}
		out.ToolCalls = append(out.ToolCalls, ToolCall{ID: call.ID, Name: call.Function.Name, Arguments: json.RawMessage(call.Function.Arguments)})
	}
	out.Usage = Usage{
		InputTokens: parsed.Usage.PromptTokens, OutputTokens: parsed.Usage.CompletionTokens,
		CachedTokens: parsed.Usage.PromptTokensDetails.CachedTokens,
	}
	if parsed.Usage.Cost != nil && *parsed.Usage.Cost >= 0 && *parsed.Usage.Cost <= 1000000 {
		out.Usage.ReportedCostUSD = *parsed.Usage.Cost
		out.Usage.HasReportedCost = true
	}
	if structured {
		trimmed := bytes.TrimSpace([]byte(out.Content))
		if len(trimmed) == 0 || len(trimmed) > 256*1024 || !json.Valid(trimmed) {
			return Response{}, &ProviderError{Kind: ErrModelOutput, Provider: string(cfg.Type), Model: out.Model, Message: "model did not return valid JSON"}
		}
		out.Structured = append(json.RawMessage(nil), trimmed...)
	}
	return out, nil
}

func (p *openAIProvider) Embed(ctx context.Context, req EmbeddingRequest) (EmbeddingResponse, error) {
	if len(req.Inputs) == 0 || len(req.Inputs) > 128 {
		return EmbeddingResponse{}, &ProviderError{Kind: ErrInvalidRequest, Provider: string(p.cfg.Type), Model: p.cfg.Model, Message: "embedding inputs out of range"}
	}
	model := strings.TrimSpace(req.Model)
	if model == "" {
		model = p.cfg.Model
	}
	body := map[string]any{"model": model, "input": req.Inputs}
	if req.Dimensions > 0 {
		body["dimensions"] = req.Dimensions
	}
	raw, err := p.do(ctx, "embeddings", body, model)
	if err != nil {
		return EmbeddingResponse{}, err
	}
	var parsed struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
		Usage struct {
			PromptTokens int64 `json:"prompt_tokens"`
			TotalTokens  int64 `json:"total_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil || len(parsed.Data) != len(req.Inputs) {
		return EmbeddingResponse{}, &ProviderError{Kind: ErrUnavailable, Provider: string(p.cfg.Type), Model: model, Message: "invalid embedding response"}
	}
	vectors := make([][]float32, len(req.Inputs))
	dim := 0
	for _, item := range parsed.Data {
		if item.Index < 0 || item.Index >= len(vectors) || vectors[item.Index] != nil || len(item.Embedding) == 0 || len(item.Embedding) > 8192 {
			return EmbeddingResponse{}, &ProviderError{Kind: ErrUnavailable, Provider: string(p.cfg.Type), Model: model, Message: "invalid embedding vector"}
		}
		if dim == 0 {
			dim = len(item.Embedding)
		} else if len(item.Embedding) != dim {
			return EmbeddingResponse{}, &ProviderError{Kind: ErrUnavailable, Provider: string(p.cfg.Type), Model: model, Message: "embedding dimension mismatch"}
		}
		vectors[item.Index] = item.Embedding
	}
	return EmbeddingResponse{Provider: string(p.cfg.Type), Model: model, ProviderID: p.cfg.ID, Dimensions: dim, Vectors: vectors, Usage: Usage{InputTokens: parsed.Usage.PromptTokens}}, nil
}

func dataURL(image Image) string {
	if image.URL != "" {
		return image.URL
	}
	return "data:" + image.MIME + ";base64," + image.Base64
}
