package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"

	"app/services/acceptancebudget"
)

var geminiCallSequence atomic.Uint64

type geminiProvider struct {
	cfg  Config
	caps Capabilities
}

func NewGemini(cfg Config) (Provider, error) {
	if cfg.Type != TypeGemini {
		return nil, errors.New("invalid Gemini provider type")
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &geminiProvider{cfg: cfg, caps: CapabilitiesFor(cfg)}, nil
}

func (p *geminiProvider) Config() Config             { return p.cfg }
func (p *geminiProvider) Capabilities() Capabilities { return p.caps }

func (p *geminiProvider) model(req Request) string {
	if strings.TrimSpace(req.Model) != "" {
		return strings.TrimSpace(req.Model)
	}
	return p.cfg.Model
}

func (p *geminiProvider) endpoint(model, method string) (string, error) {
	base := strings.TrimRight(p.cfg.baseURL(), "/")
	u, err := url.Parse(base)
	if err != nil || u.Host == "" {
		return "", errors.New("invalid Gemini endpoint")
	}
	if strings.Contains(u.Path, ":") {
		if strings.HasSuffix(u.Path, ":generateContent") && method == "generateContent" {
			return u.String(), nil
		}
		if strings.HasSuffix(u.Path, ":batchEmbedContents") && method == "batchEmbedContents" {
			return u.String(), nil
		}
		return "", errors.New("Gemini base URL must not contain a method suffix")
	}
	path := strings.TrimRight(u.Path, "/")
	if !strings.HasSuffix(path, "/models") {
		path = strings.TrimSuffix(path, "/") + "/models"
	}
	u.Path = path + "/" + url.PathEscape(model) + ":" + method
	return u.String(), nil
}

func (p *geminiProvider) Complete(ctx context.Context, req Request) (Response, error) {
	model := p.model(req)
	if !modelPattern.MatchString(model) || len(req.Messages) == 0 {
		return Response{}, &ProviderError{Kind: ErrInvalidRequest, Provider: string(TypeGemini), Model: model, Message: "invalid Gemini request"}
	}
	if req.Stream {
		return Response{}, &ProviderError{Kind: ErrUnsupported, Provider: string(TypeGemini), Model: model, Message: "streaming not implemented in this adapter"}
	}
	system, contents, err := geminiContents(req.Messages)
	if err != nil {
		return Response{}, &ProviderError{Kind: ErrInvalidRequest, Provider: string(TypeGemini), Model: model, Message: err.Error(), Cause: err}
	}
	body := map[string]any{"contents": contents}
	if system != "" {
		body["systemInstruction"] = map[string]any{"parts": []any{map[string]any{"text": system}}}
	}
	gen := map[string]any{}
	if req.MaxTokens > 0 {
		gen["maxOutputTokens"] = req.MaxTokens
	}
	if req.Temperature != nil {
		gen["temperature"] = *req.Temperature
	}
	if len(req.ResponseSchema) > 0 {
		var schema any
		if json.Unmarshal(req.ResponseSchema, &schema) != nil {
			return Response{}, &ProviderError{Kind: ErrInvalidRequest, Provider: string(TypeGemini), Model: model, Message: "invalid response schema"}
		}
		gen["responseMimeType"] = "application/json"
		gen["responseSchema"] = schema
	}
	if len(gen) > 0 {
		body["generationConfig"] = gen
	}
	if len(req.Tools) > 0 {
		decl := make([]any, 0, len(req.Tools))
		for _, tool := range req.Tools {
			var params any
			if len(tool.Parameters) > 0 && json.Unmarshal(tool.Parameters, &params) != nil {
				return Response{}, &ProviderError{Kind: ErrInvalidRequest, Provider: string(TypeGemini), Model: model, Message: "invalid tool schema"}
			}
			params = geminiSchema(params)
			decl = append(decl, map[string]any{"name": tool.Name, "description": tool.Description, "parameters": params})
		}
		body["tools"] = []any{map[string]any{"functionDeclarations": decl}}
		mode := "AUTO"
		var allowed []string
		switch req.ToolChoice {
		case "none":
			mode = "NONE"
		case "required":
			mode = "ANY"
		case "", "auto":
			mode = "AUTO"
		default:
			mode = "ANY"
			allowed = []string{req.ToolChoice}
		}
		cfg := map[string]any{"mode": mode}
		if len(allowed) > 0 {
			cfg["allowedFunctionNames"] = allowed
		}
		body["toolConfig"] = map[string]any{"functionCallingConfig": cfg}
	}
	endpoint, err := p.endpoint(model, "generateContent")
	if err != nil {
		return Response{}, &ProviderError{Kind: ErrInvalidRequest, Provider: string(TypeGemini), Model: model, Message: err.Error()}
	}
	raw, err := p.do(ctx, endpoint, body, model, "generate_content")
	if err != nil {
		return Response{}, err
	}
	return parseGeminiResponse(p.cfg, model, raw, len(req.ResponseSchema) > 0)
}

// geminiSchema drops JSON Schema keywords that Gemini's FunctionDeclaration
// schema rejects while preserving the declared properties and requirements.
func geminiSchema(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			if k == "additionalProperties" || k == "$schema" {
				continue
			}
			out[k] = geminiSchema(val)
		}
		if raw, ok := out["type"]; ok {
			if names, ok := geminiTypeList(raw); ok {
				nonNull := make([]string, 0, len(names))
				nullable := false
				for _, name := range names {
					if name == "null" {
						nullable = true
					} else if name != "" {
						nonNull = append(nonNull, name)
					}
				}
				if len(nonNull) == 1 {
					out["type"] = nonNull[0]
					if nullable {
						out["nullable"] = true
					}
				}
			}
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = geminiSchema(val)
		}
		return out
	default:
		return v
	}
}

func geminiTypeList(v any) ([]string, bool) {
	switch x := v.(type) {
	case []any:
		out := make([]string, 0, len(x))
		for _, item := range x {
			s, ok := item.(string)
			if !ok {
				return nil, false
			}
			out = append(out, s)
		}
		return out, len(out) > 0
	case []string:
		return x, len(x) > 0
	default:
		return nil, false
	}
}

func geminiContents(messages []Message) (string, []any, error) {
	var system strings.Builder
	contents := make([]any, 0, len(messages))
	for _, m := range messages {
		switch m.Role {
		case "system", "developer":
			if system.Len() > 0 {
				system.WriteString("\n")
			}
			system.WriteString(m.Content)
		case "user":
			parts := []any{}
			if m.Content != "" {
				parts = append(parts, map[string]any{"text": m.Content})
			}
			for _, img := range m.Images {
				if img.Base64 != "" {
					parts = append(parts, map[string]any{"inlineData": map[string]any{"mimeType": img.MIME, "data": img.Base64}})
				} else if img.URL != "" {
					parts = append(parts, map[string]any{"fileData": map[string]any{"fileUri": img.URL, "mimeType": img.MIME}})
				}
			}
			if len(parts) == 0 {
				return "", nil, errors.New("empty user message")
			}
			contents = append(contents, map[string]any{"role": "user", "parts": parts})
		case "assistant", "model":
			parts := []any{}
			if m.Content != "" {
				parts = append(parts, map[string]any{"text": m.Content})
			}
			for _, call := range m.ToolCalls {
				var args any = map[string]any{}
				if len(call.Arguments) > 0 {
					if err := json.Unmarshal(call.Arguments, &args); err != nil {
						return "", nil, errors.New("invalid assistant tool call arguments")
					}
				}
				parts = append(parts, map[string]any{"functionCall": map[string]any{"name": call.Name, "args": args}})
			}
			if len(parts) == 0 {
				return "", nil, errors.New("empty model message")
			}
			contents = append(contents, map[string]any{"role": "model", "parts": parts})
		case "tool", "function":
			name := m.Name
			if name == "" {
				name = "tool"
			}
			var response any = map[string]any{"result": m.Content}
			var parsed any
			if json.Unmarshal([]byte(m.Content), &parsed) == nil {
				if obj, ok := parsed.(map[string]any); ok {
					response = obj
				}
			}
			contents = append(contents, map[string]any{"role": "user", "parts": []any{map[string]any{"functionResponse": map[string]any{"name": name, "response": response}}}})
		default:
			return "", nil, errors.New("unsupported message role")
		}
	}
	return system.String(), contents, nil
}

func (p *geminiProvider) do(ctx context.Context, endpoint string, body any, model string, endpointClass string) ([]byte, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, &ProviderError{Kind: ErrInvalidRequest, Provider: string(TypeGemini), Model: model, Message: "invalid request JSON", Cause: err}
	}
	callCtx, cancel := context.WithTimeout(ctx, p.cfg.Timeout())
	defer cancel()
	req, err := http.NewRequestWithContext(callCtx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, &ProviderError{Kind: ErrInvalidRequest, Provider: string(TypeGemini), Model: model, Message: "invalid Gemini request", Cause: err}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("x-goog-api-key", p.cfg.APIKey)
	var reservation acceptancebudget.Reservation
	if endpointClass != "" {
		reservation, err = acceptancebudget.Reserve(ctx, string(TypeGemini), model, endpointClass)
		if err != nil {
			return nil, budgetGuardError(err, string(TypeGemini), model)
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
		message := "Gemini request failed"
		resultClass := "transport_error"
		timedOut := false
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(callCtx.Err(), context.DeadlineExceeded) {
			kind = ErrTimeout
			resultClass = "timeout"
			timedOut = true
		} else if errors.Is(err, context.Canceled) || errors.Is(callCtx.Err(), context.Canceled) {
			kind = ErrCancelled
			message = "Gemini request cancelled"
			resultClass = "cancelled"
		}
		completeBudget(resultClass, 0, timedOut)
		return nil, &ProviderError{Kind: kind, Provider: string(TypeGemini), Model: model, Message: message, Cause: err}
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxProviderResponse+1))
	if err != nil || len(raw) > maxProviderResponse {
		completeBudget("response_unreadable", res.StatusCode, false)
		return nil, &ProviderError{Kind: ErrUnavailable, Provider: string(TypeGemini), Model: model, Message: "Gemini response unreadable or too large", Cause: err}
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		completeBudget("http_error", res.StatusCode, false)
		pe := classifyStatus(string(TypeGemini), model, res.StatusCode)
		var bodyErr struct {
			Error struct {
				Message string `json:"message"`
				Status  string `json:"status"`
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

func parseGeminiResponse(cfg Config, model string, raw []byte, structured bool) (Response, error) {
	var parsed struct {
		Candidates []struct {
			FinishReason string `json:"finishReason"`
			Content      struct {
				Parts []struct {
					Text         string `json:"text"`
					Thought      bool   `json:"thought"`
					FunctionCall *struct {
						Name string          `json:"name"`
						Args json.RawMessage `json:"args"`
					} `json:"functionCall"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
		PromptFeedback struct {
			BlockReason string `json:"blockReason"`
		} `json:"promptFeedback"`
		UsageMetadata struct {
			PromptTokenCount        int64 `json:"promptTokenCount"`
			CandidatesTokenCount    int64 `json:"candidatesTokenCount"`
			CachedContentTokenCount int64 `json:"cachedContentTokenCount"`
		} `json:"usageMetadata"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return Response{}, &ProviderError{Kind: ErrUnavailable, Provider: string(TypeGemini), Model: model, Message: "invalid Gemini response", Cause: err}
	}
	if parsed.PromptFeedback.BlockReason != "" || len(parsed.Candidates) == 0 {
		return Response{}, &ProviderError{Kind: ErrModelRefusal, Provider: string(TypeGemini), Model: model, Message: "Gemini blocked or omitted the candidate"}
	}
	choice := parsed.Candidates[0]
	switch strings.ToUpper(choice.FinishReason) {
	case "SAFETY", "RECITATION", "BLOCKLIST", "PROHIBITED_CONTENT", "SPII":
		return Response{}, &ProviderError{Kind: ErrModelRefusal, Provider: string(TypeGemini), Model: model, Message: "Gemini refused the request"}
	}
	var text strings.Builder
	out := Response{Provider: string(TypeGemini), Model: model, FinishReason: strings.ToLower(choice.FinishReason), Raw: append(json.RawMessage(nil), raw...)}
	for _, part := range choice.Content.Parts {
		if part.FunctionCall != nil {
			args := part.FunctionCall.Args
			if len(args) == 0 || string(args) == "null" {
				args = json.RawMessage("{}")
			}
			if part.FunctionCall.Name == "" || !json.Valid(args) || len(args) > 32000 {
				return Response{}, &ProviderError{Kind: ErrModelOutput, Provider: string(TypeGemini), Model: model, Message: "invalid function call from Gemini"}
			}
			// Gemini does not return tool-call IDs. Use a process-unique sequence
			// so multiple tool calls in one ADK turn cannot collide.
			out.ToolCalls = append(out.ToolCalls, ToolCall{ID: fmt.Sprintf("gemini_call_%d", geminiCallSequence.Add(1)), Name: part.FunctionCall.Name, Arguments: args})
			continue
		}
		if !part.Thought {
			text.WriteString(part.Text)
		}
	}
	out.Content = text.String()
	out.Usage = Usage{
		InputTokens:  parsed.UsageMetadata.PromptTokenCount,
		OutputTokens: parsed.UsageMetadata.CandidatesTokenCount,
		CachedTokens: parsed.UsageMetadata.CachedContentTokenCount,
	}
	if structured {
		trimmed := bytes.TrimSpace([]byte(out.Content))
		if len(trimmed) == 0 || len(trimmed) > 256*1024 || !json.Valid(trimmed) {
			return Response{}, &ProviderError{Kind: ErrModelOutput, Provider: string(TypeGemini), Model: model, Message: "Gemini did not return valid JSON"}
		}
		out.Structured = append(json.RawMessage(nil), trimmed...)
	}
	return out, nil
}

func (p *geminiProvider) Embed(ctx context.Context, req EmbeddingRequest) (EmbeddingResponse, error) {
	if len(req.Inputs) == 0 || len(req.Inputs) > 128 {
		return EmbeddingResponse{}, &ProviderError{Kind: ErrInvalidRequest, Provider: string(TypeGemini), Model: p.cfg.Model, Message: "embedding inputs out of range"}
	}
	model := strings.TrimSpace(req.Model)
	if model == "" {
		model = p.cfg.Model
	}
	requests := make([]any, 0, len(req.Inputs))
	for _, input := range req.Inputs {
		item := map[string]any{"model": "models/" + model, "content": map[string]any{"parts": []any{map[string]any{"text": input}}}}
		if req.Dimensions > 0 {
			item["outputDimensionality"] = req.Dimensions
		}
		requests = append(requests, item)
	}
	endpoint, err := p.endpoint(model, "batchEmbedContents")
	if err != nil {
		return EmbeddingResponse{}, &ProviderError{Kind: ErrInvalidRequest, Provider: string(TypeGemini), Model: model, Message: err.Error()}
	}
	raw, err := p.do(ctx, endpoint, map[string]any{"requests": requests}, model, "")
	if err != nil {
		return EmbeddingResponse{}, err
	}
	var parsed struct {
		Embeddings []struct {
			Values []float32 `json:"values"`
		} `json:"embeddings"`
	}
	if json.Unmarshal(raw, &parsed) != nil || len(parsed.Embeddings) != len(req.Inputs) {
		return EmbeddingResponse{}, &ProviderError{Kind: ErrUnavailable, Provider: string(TypeGemini), Model: model, Message: "invalid embedding response"}
	}
	vectors := make([][]float32, len(parsed.Embeddings))
	dim := 0
	for i, emb := range parsed.Embeddings {
		if len(emb.Values) == 0 || len(emb.Values) > 8192 || (dim != 0 && len(emb.Values) != dim) {
			return EmbeddingResponse{}, &ProviderError{Kind: ErrUnavailable, Provider: string(TypeGemini), Model: model, Message: "invalid embedding dimension"}
		}
		dim = len(emb.Values)
		vectors[i] = emb.Values
	}
	return EmbeddingResponse{Provider: string(TypeGemini), Model: model, ProviderID: p.cfg.ID, Dimensions: dim, Vectors: vectors}, nil
}
