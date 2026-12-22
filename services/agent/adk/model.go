package adk

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"iter"
	"strconv"
	"strings"
	"time"

	agentcontext "app/services/agent/context"
	"app/services/agent/providers"
	"app/services/agent/tokenizer"

	adkmodel "google.golang.org/adk/model"
	"google.golang.org/genai"
)

type ModelAdapterOptions struct {
	Counter           agentcontext.TokenCounter
	InputLimit        int
	MaxRequestBytes   int
	MaxOutputTokens   int
	RequireToolChoice bool
	DisplayName       string
	OnRouteResult     func(providers.RouteResult)
}

// ModelAdapter exposes an existing ChiChi provider, or the shared provider
// router, as an ADK LLM. ADK's llmagent/runner orchestration calls this adapter
// for every model step; ChiChi's provider registry remains the source of
// credentials, capabilities, routing and error classification.
type ModelAdapter struct {
	provider     providers.Provider
	router       *providers.Router
	route        providers.Route
	requestModel string
	displayName  string
	options      ModelAdapterOptions
}

func NewModelAdapter(provider providers.Provider, model string) (*ModelAdapter, error) {
	return NewModelAdapterWithOptions(provider, model, ModelAdapterOptions{})
}

func NewModelAdapterWithOptions(provider providers.Provider, model string, options ModelAdapterOptions) (*ModelAdapter, error) {
	if provider == nil {
		return nil, errors.New("provider required")
	}
	model = strings.TrimSpace(model)
	if model == "" {
		model = provider.Config().Model
	}
	if model == "" {
		return nil, errors.New("model required")
	}
	display := strings.TrimSpace(options.DisplayName)
	if display == "" {
		display = model
	}
	return &ModelAdapter{
		provider: provider, requestModel: model, displayName: display, options: options,
	}, nil
}

// NewRouteModelAdapter exposes the workspace-scoped provider router and route
// as an ADK LLM. requestModel may be empty so each routed provider uses its
// own configured model (fallback providers often differ from the primary).
func NewRouteModelAdapter(router *providers.Router, route providers.Route, requestModel string, options ModelAdapterOptions) (*ModelAdapter, error) {
	if router == nil {
		return nil, errors.New("provider router required")
	}
	if err := route.Validate(); err != nil {
		return nil, errors.New("invalid model route")
	}
	display := strings.TrimSpace(options.DisplayName)
	if display == "" {
		display = strings.TrimSpace(requestModel)
	}
	if display == "" {
		display = "configured-model"
	}
	return &ModelAdapter{
		router: router, route: route, requestModel: strings.TrimSpace(requestModel),
		displayName: display, options: options,
	}, nil
}

var _ adkmodel.LLM = (*ModelAdapter)(nil)

func (m *ModelAdapter) Name() string {
	if m == nil {
		return ""
	}
	if m.displayName != "" {
		return m.displayName
	}
	if m.provider != nil {
		if m.requestModel != "" {
			return m.requestModel
		}
		return m.provider.Config().Model
	}
	return m.requestModel
}

func (m *ModelAdapter) GenerateContent(ctx context.Context, req *adkmodel.LLMRequest, stream bool) iter.Seq2[*adkmodel.LLMResponse, error] {
	return func(yield func(*adkmodel.LLMResponse, error) bool) {
		if m == nil || (m.provider == nil && m.router == nil) {
			yield(nil, errors.New("ADK model adapter not configured"))
			return
		}
		if stream {
			yield(nil, &providers.ProviderError{
				Kind: providers.ErrUnsupported, Provider: m.providerName(),
				Model: m.requestModel, Message: "streaming is not implemented by the configured ChiChi provider adapter",
			})
			return
		}
		if ctx == nil {
			yield(nil, errors.New("ADK model context required"))
			return
		}
		if err := ctx.Err(); err != nil {
			yield(nil, err)
			return
		}
		if req == nil {
			yield(nil, errors.New("nil LLM request"))
			return
		}
		preq, err := m.buildProviderRequest(req)
		if err != nil {
			yield(nil, err)
			return
		}
		if err := m.enforceRequestBudget(preq); err != nil {
			yield(nil, err)
			return
		}
		response, err := m.complete(ctx, preq)
		if err != nil {
			yield(nil, err)
			return
		}
		message, err := m.responseToADK(response)
		if err != nil {
			yield(nil, err)
			return
		}
		yield(message, nil)
	}
}

func (m *ModelAdapter) providerName() string {
	if m != nil && m.provider != nil {
		return string(m.provider.Config().Type)
	}
	if m != nil && len(m.route.Primary) > 0 {
		return ""
	}
	return ""
}

func (m *ModelAdapter) buildProviderRequest(req *adkmodel.LLMRequest) (providers.Request, error) {
	preq := providers.Request{Model: m.requestModel, Stream: false}
	if req.Config != nil {
		if req.Config.SystemInstruction != nil {
			if text := contentText(req.Config.SystemInstruction); text != "" {
				preq.Messages = append(preq.Messages, providers.Message{Role: "system", Content: text})
			}
		}
		if req.Config.MaxOutputTokens > 0 {
			preq.MaxTokens = int(req.Config.MaxOutputTokens)
		}
		if req.Config.Temperature != nil {
			v := float64(*req.Config.Temperature)
			preq.Temperature = &v
		}
		if req.Config.ResponseJsonSchema != nil {
			raw, err := json.Marshal(req.Config.ResponseJsonSchema)
			if err != nil || len(raw) > 256*1024 {
				return preq, errors.New("invalid response schema")
			}
			preq.ResponseSchema = raw
		} else if req.Config.ResponseSchema != nil {
			raw, err := json.Marshal(req.Config.ResponseSchema)
			if err != nil || len(raw) > 256*1024 {
				return preq, errors.New("invalid response schema")
			}
			preq.ResponseSchema = raw
		}
		for _, tool := range req.Config.Tools {
			if tool == nil {
				continue
			}
			for _, decl := range tool.FunctionDeclarations {
				if decl == nil || decl.Name == "" {
					continue
				}
				params := json.RawMessage(`{"type":"object","properties":{}}`)
				if decl.ParametersJsonSchema != nil {
					if raw, err := json.Marshal(decl.ParametersJsonSchema); err == nil && json.Valid(raw) && len(raw) <= 128*1024 {
						params = raw
					}
				} else if decl.Parameters != nil {
					if raw, err := json.Marshal(decl.Parameters); err == nil && json.Valid(raw) && len(raw) <= 128*1024 {
						params = raw
					}
				}
				preq.Tools = append(preq.Tools, providers.ToolDefinition{
					Name: decl.Name, Description: decl.Description, Parameters: params,
				})
			}
		}
		if len(preq.Tools) > 0 {
			if req.Config.ToolConfig != nil && req.Config.ToolConfig.FunctionCallingConfig != nil {
				cfg := req.Config.ToolConfig.FunctionCallingConfig
				switch cfg.Mode {
				case genai.FunctionCallingConfigModeNone:
					preq.ToolChoice = "none"
				case genai.FunctionCallingConfigModeAny:
					preq.ToolChoice = "required"
					if len(cfg.AllowedFunctionNames) == 1 {
						preq.ToolChoice = cfg.AllowedFunctionNames[0]
					}
				case genai.FunctionCallingConfigModeAuto, genai.FunctionCallingConfigModeValidated:
					preq.ToolChoice = "auto"
				default:
					if m.options.RequireToolChoice {
						preq.ToolChoice = "required"
					}
				}
			} else if m.options.RequireToolChoice {
				preq.ToolChoice = "required"
			}
		}
	}
	if m.options.MaxOutputTokens > 0 {
		if preq.MaxTokens <= 0 || preq.MaxTokens > m.options.MaxOutputTokens {
			preq.MaxTokens = m.options.MaxOutputTokens
		}
	}
	if preq.MaxTokens <= 0 {
		preq.MaxTokens = 2000
	}
	if len(req.Contents) == 0 {
		return preq, errors.New("ADK request has no contents")
	}
	for _, content := range req.Contents {
		messages, err := contentToProviderMessages(content)
		if err != nil {
			return preq, err
		}
		preq.Messages = append(preq.Messages, messages...)
	}
	if len(preq.Messages) == 0 {
		return preq, errors.New("ADK request has no convertible messages")
	}
	return preq, nil
}

func (m *ModelAdapter) enforceRequestBudget(preq providers.Request) error {
	maxBytes := m.options.MaxRequestBytes
	if maxBytes <= 0 || maxBytes > tokenizer.HardMaxRequestBytes {
		maxBytes = tokenizer.HardMaxRequestBytes
	}
	if m.options.InputLimit <= 0 && m.options.MaxRequestBytes <= 0 && m.options.Counter == nil {
		return nil
	}
	raw, extraTokens, originalBytes, err := agentcontext.BudgetJSON(preq)
	if err != nil {
		return errors.New("invalid model request")
	}
	if originalBytes > maxBytes {
		return tokenizer.ErrRequestTooLarge
	}
	if m.options.InputLimit > 0 {
		counter := m.options.Counter
		if counter == nil {
			counter = tokenizer.Resolve("", "").Counter
		}
		if counter.Count(string(raw))+extraTokens > m.options.InputLimit {
			return agentcontext.ErrContextOverflow
		}
	}
	return nil
}

func (m *ModelAdapter) complete(ctx context.Context, preq providers.Request) (providers.Response, error) {
	if m.router != nil {
		result, err := m.router.Complete(ctx, m.route, preq)
		if m.options.OnRouteResult != nil {
			m.options.OnRouteResult(result)
		}
		if err != nil {
			return providers.Response{}, err
		}
		resp := result.Response
		if resp.Model == "" {
			resp.Model = m.requestModel
		}
		return resp, nil
	}
	if m.provider == nil {
		return providers.Response{}, errors.New("provider unavailable")
	}
	started := time.Now()
	resp, err := m.provider.Complete(ctx, preq)
	cfg := m.provider.Config()
	attempt := providers.Attempt{
		ProviderID: cfg.ID, Provider: string(cfg.Type), Model: preq.Model, DurationMS: time.Since(started).Milliseconds(),
	}
	if attempt.Model == "" {
		attempt.Model = cfg.Model
	}
	result := providers.RouteResult{}
	if err != nil {
		pe := providers.ClassifyError(err)
		attempt.ErrorKind = pe.Kind
		attempt.Status = pe.Status
		result.Attempts = []providers.Attempt{attempt}
		if m.options.OnRouteResult != nil {
			m.options.OnRouteResult(result)
		}
		return providers.Response{}, err
	}
	if resp.Model != "" {
		attempt.Model = resp.Model
	}
	attempt.Success = true
	attempt.Usage = resp.Usage
	result.Response = resp
	result.UsedProviderID = cfg.ID
	result.Attempts = []providers.Attempt{attempt}
	if m.options.OnRouteResult != nil {
		m.options.OnRouteResult(result)
	}
	if resp.Model == "" {
		resp.Model = cfg.Model
	}
	return resp, nil
}

func (m *ModelAdapter) responseToADK(resp providers.Response) (*adkmodel.LLMResponse, error) {
	finishReason := strings.ToLower(strings.TrimSpace(resp.FinishReason))
	if finishReason == "length" || finishReason == "max_tokens" {
		return nil, &providers.ProviderError{
			Kind: providers.ErrModelOutput, Provider: resp.Provider, Model: resp.Model,
			Message: "provider response was truncated by the output token limit",
		}
	}
	if resp.Content == "" && len(resp.ToolCalls) == 0 {
		return nil, &providers.ProviderError{
			Kind: providers.ErrModelOutput, Provider: resp.Provider, Model: resp.Model,
			Message: "provider returned an empty response",
		}
	}
	if len(resp.ToolCalls) > 1 {
		return nil, &providers.ProviderError{
			Kind: providers.ErrModelOutput, Provider: resp.Provider, Model: resp.Model,
			Message: "provider returned multiple tool calls",
		}
	}
	parts := make([]*genai.Part, 0, len(resp.ToolCalls)+1)
	if resp.Content != "" {
		parts = append(parts, genai.NewPartFromText(resp.Content))
	}
	for _, call := range resp.ToolCalls {
		if strings.TrimSpace(call.Name) == "" || len(call.Arguments) == 0 || len(call.Arguments) > 32000 || !json.Valid(call.Arguments) {
			return nil, &providers.ProviderError{
				Kind: providers.ErrModelOutput, Provider: resp.Provider, Model: resp.Model,
				Message: "provider returned invalid tool arguments",
			}
		}
		var args map[string]any
		if err := json.Unmarshal(call.Arguments, &args); err != nil {
			return nil, &providers.ProviderError{
				Kind: providers.ErrModelOutput, Provider: resp.Provider, Model: resp.Model,
				Message: "provider returned invalid tool arguments",
			}
		}
		if args == nil {
			args = map[string]any{}
		}
		part := genai.NewPartFromFunctionCall(call.Name, args)
		if call.ID != "" {
			part.FunctionCall.ID = call.ID
		}
		parts = append(parts, part)
	}
	if len(parts) == 0 {
		return nil, errors.New("provider returned no usable response parts")
	}
	content := genai.NewContentFromParts(parts, genai.RoleModel)
	return &adkmodel.LLMResponse{
		Content:       content,
		ModelVersion:  resp.Model,
		TurnComplete:  true,
		FinishReason:  mapFinishReason(resp.FinishReason),
		UsageMetadata: usageMetadata(resp.Usage),
	}, nil
}

func usageMetadata(usage providers.Usage) *genai.GenerateContentResponseUsageMetadata {
	return &genai.GenerateContentResponseUsageMetadata{
		PromptTokenCount:        clampInt32(usage.InputTokens),
		CandidatesTokenCount:    clampInt32(usage.OutputTokens),
		CachedContentTokenCount: clampInt32(usage.CachedTokens),
	}
}

func contentToProviderMessages(content *genai.Content) ([]providers.Message, error) {
	if content == nil {
		return nil, nil
	}
	role := "user"
	if content.Role == genai.RoleModel {
		role = "assistant"
	}
	text := []string{}
	toolCalls := []providers.ToolCall{}
	toolMessages := []providers.Message{}
	images := []providers.Image{}
	callIndex := 0
	for _, part := range content.Parts {
		if part == nil {
			continue
		}
		if part.Text != "" && !part.Thought {
			text = append(text, part.Text)
		}
		if part.FunctionCall != nil {
			callIndex++
			args := json.RawMessage("{}")
			if part.FunctionCall.Args != nil {
				raw, err := json.Marshal(part.FunctionCall.Args)
				if err != nil || len(raw) > 32000 {
					return nil, errors.New("invalid function call arguments")
				}
				args = raw
			}
			id := part.FunctionCall.ID
			if id == "" {
				id = "adk_call_" + strconv.Itoa(callIndex)
			}
			toolCalls = append(toolCalls, providers.ToolCall{ID: id, Name: part.FunctionCall.Name, Arguments: args})
		}
		if part.FunctionResponse != nil {
			raw, err := json.Marshal(part.FunctionResponse.Response)
			if err != nil {
				raw = []byte("{}")
			}
			if len(raw) > 64000 {
				return nil, errors.New("function response too large")
			}
			toolMessages = append(toolMessages, providers.Message{
				Role: "tool", Name: part.FunctionResponse.Name,
				ToolCallID: part.FunctionResponse.ID, Content: string(raw),
			})
		}
		if part.InlineData != nil {
			images = append(images, providers.Image{
				MIME: part.InlineData.MIMEType, Base64: base64.StdEncoding.EncodeToString(part.InlineData.Data),
			})
		} else if part.FileData != nil {
			images = append(images, providers.Image{MIME: part.FileData.MIMEType, URL: part.FileData.FileURI})
		}
	}
	out := []providers.Message{}
	if len(toolMessages) > 0 {
		out = append(out, toolMessages...)
		if len(text) == 0 && len(toolCalls) == 0 && len(images) == 0 {
			return out, nil
		}
	}
	msg := providers.Message{
		Role: role, Content: strings.Join(text, "\n"), ToolCalls: toolCalls, Images: images,
	}
	if msg.Content != "" || len(msg.ToolCalls) > 0 || len(msg.Images) > 0 {
		out = append(out, msg)
	}
	return out, nil
}

func mapFinishReason(reason string) genai.FinishReason {
	switch strings.ToLower(reason) {
	case "length", "max_tokens":
		return genai.FinishReasonMaxTokens
	case "content_filter", "safety", "recitation", "blocklist", "prohibited_content", "spii":
		return genai.FinishReasonProhibitedContent
	case "", "stop", "tool_calls", "end_turn", "completed":
		return genai.FinishReasonStop
	default:
		return genai.FinishReasonOther
	}
}

func clampInt32(v int64) int32 {
	if v < 0 {
		return 0
	}
	if v > 2_147_483_647 {
		return 2_147_483_647
	}
	return int32(v)
}
