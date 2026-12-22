package agent

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"app/services/agent/adk"
	agentcontext "app/services/agent/context"
	"app/services/agent/providers"
	agentruntime "app/services/agent/runtime"
	"app/services/agent/tokenizer"
	"app/services/gateways"

	adksession "google.golang.org/adk/session"
	"google.golang.org/genai"
)

// adkTurnBudget bounds the shared model call budget across the parent and
// delegated agents of one user turn. Google ADK's runner owns the actual loop.
type adkTurnBudget struct {
	mu        sync.Mutex
	remaining int
}

func newADKTurnBudget(limit int) *adkTurnBudget {
	if limit < 1 {
		limit = 1
	}
	if limit > 64 {
		limit = 64
	}
	return &adkTurnBudget{remaining: limit}
}

func (b *adkTurnBudget) Remaining() int {
	if b == nil {
		return 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.remaining
}

func (b *adkTurnBudget) Consume() error {
	if b == nil {
		return adk.ErrModelCallLimit
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.remaining <= 0 {
		return adk.ErrModelCallLimit
	}
	b.remaining--
	return nil
}

func (b *adkTurnBudget) Take(n int) error {
	if n <= 0 {
		return nil
	}
	if b == nil {
		return adk.ErrModelCallLimit
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.remaining < n {
		return adk.ErrModelCallLimit
	}
	b.remaining -= n
	return nil
}

func (b *adkTurnBudget) consumeUsed(n int) {
	if n <= 0 || b == nil {
		return
	}
	b.mu.Lock()
	if n > b.remaining {
		n = b.remaining
	}
	b.remaining -= n
	b.mu.Unlock()
}

type adkTurnBuilder struct {
	rootConfig  Config
	rootOptions RunOptions
	workspace   string
	runID       string
	traceID     string
	metrics     *runMetrics
	budget      *adkTurnBudget
	maxDepth    int
	depth       int
	visited     map[string]bool
	question    string
	history     []Turn
	quote       string
}

func callLimitFor(options RunOptions) int {
	if options.Studio != nil {
		return options.Studio.Config.CallLimit()
	}
	return 5
}

func depthLimitFor(options RunOptions) int {
	if options.Studio != nil {
		return options.Studio.Config.DepthLimit()
	}
	return 2
}

// buildPlan constructs a native Google ADK plan for one ChiChi turn. It
// resolves the Studio profile, unified provider/route, context budget and tool
// permissions for the sole Google ADK runtime.
func (b *adkTurnBuilder) buildPlan(ctx context.Context, input agentruntime.RunInput) (*adk.Plan, error) {
	if b == nil || b.budget == nil {
		return nil, errors.New("ADK turn builder is not configured")
	}
	opts := b.rootOptions
	profile := Profile{}
	system := instructions
	if opts.Studio != nil {
		profile = opts.Studio.Current
		system = profileInstructions(profile)
		if !profile.AllowsTool("prepare_business_request") {
			opts.Prepare = nil
		}
		if !profile.AllowsTool("lookup_customer_status") {
			opts.PrivateLookup = nil
		}
		if !profile.AllowsTool("find_similar_offerings") {
			opts.Vector.Enabled = false
		}
	}
	if language, ok := supportedLanguage(opts.DefaultLanguage); ok {
		system += "\nBusiness primary language: " + language + ". Use it only when the customer has no recognizable language yet; always mirror the customer's language otherwise."
	}
	if language := detectedConversationLanguage(b.question, b.history); language != "" {
		name := languageName(language)
		system += "\nThe customer's current language is " + name + " (" + language + "). Write the entire customer-facing reply in " + name + "; never answer in English or another language unless the customer switches language."
	} else if ambiguousMessage(b.question) {
		if language, ok := supportedLanguage(opts.DefaultLanguage); ok {
			name := languageName(language)
			system += "\nThe customer's latest message has no clear language, so keep using the business primary language: " + name + " (" + language + "). Write the entire customer-facing reply in " + name + "."
		}
	}
	readOnly := opts.ReadOnly || input.ReadOnly
	if readOnly {
		opts.Prepare = nil
		opts.ExternalScope.EventKey = ""
	}
	modelCfg := b.rootConfig
	if opts.Studio != nil {
		var err error
		modelCfg, err = profile.ModelConfig(b.rootConfig)
		if err != nil {
			return nil, err
		}
	}
	var um *unifiedModel
	if opts.unified != nil {
		var err error
		um, err = opts.unified.resolve(profile)
		if err != nil {
			return nil, err
		}
	} else if profile.ProviderID != "" || profile.RouteID != "" {
		return nil, errors.New("unified provider registry is disabled")
	}
	if um == nil {
		if err := modelCfg.Validate(); err != nil {
			return nil, err
		}
	}
	var router *providers.Router
	var route providers.Route
	if um != nil {
		if opts.unified == nil || opts.unified.router == nil {
			return nil, errors.New("unified provider router unavailable")
		}
		primary, err := opts.unified.registry.Resolve(um.route.Primary)
		if err != nil {
			return nil, errors.New("model route primary provider unavailable")
		}
		pcfg := primary.Config()
		modelCfg.Provider, modelCfg.Model = string(pcfg.Type), pcfg.Model
		if um.modelOverride != "" {
			modelCfg.Model = um.modelOverride
		}
		router, route = opts.unified.router, um.route
		opts.tokenProvider, opts.tokenModel = string(pcfg.Type), modelCfg.Model
	} else {
		opts.tokenProvider, opts.tokenModel = modelCfg.Provider, modelCfg.Model
	}
	opts.resolvedUnified = um
	promptCtx, err := buildPromptContextForModel(system, modelCfg.Business, b.question, b.quote, b.history, opts, opts.tokenProvider, opts.tokenModel)
	if err != nil {
		return nil, err
	}
	inputLimit := promptCtx.budget.TotalTokens - promptCtx.budget.ReservedResponseTokens - promptCtx.budget.SafetyMarginTokens
	if inputLimit <= 0 {
		return nil, agentcontext.ErrContextOverflow
	}
	modelOptions := adk.ModelAdapterOptions{
		Counter: promptCtx.counter, InputLimit: inputLimit,
		MaxRequestBytes:   tokenizer.HardMaxRequestBytes,
		MaxOutputTokens:   promptCtx.budget.ReservedResponseTokens,
		RequireToolChoice: true,
		DisplayName:       modelCfg.Model,
		OnRouteResult: func(result providers.RouteResult) {
			recordADKProviderResult(result, profile, opts, b.metrics)
		},
	}
	var adapter *adk.ModelAdapter
	if um != nil {
		adapter, err = adk.NewRouteModelAdapter(router, route, um.modelOverride, modelOptions)
	} else {
		pcfg := providers.Config{
			ID: "legacy-ai", Workspace: b.workspace, Type: providers.Type(modelCfg.Provider),
			DisplayName: "Legacy AI", Model: modelCfg.Model, APIKey: modelCfg.Key,
			Enabled: true, TimeoutMS: 30000,
		}
		var provider providers.Provider
		provider, err = providers.NewProvider(pcfg)
		if err == nil {
			adapter, err = adk.NewModelAdapterWithOptions(provider, modelCfg.Model, modelOptions)
		}
	}
	if err != nil {
		return nil, err
	}
	inputContent, err := adkInputContent(promptCtx.text, opts.Attachments, opts.tokenProvider)
	if err != nil {
		return nil, err
	}
	visited := make(map[string]bool, len(b.visited)+1)
	for key, value := range b.visited {
		visited[key] = value
	}
	if profile.ID != "" {
		visited[profile.ID] = true
	}
	toolState, err := newADKToolState(ctx, adkToolStateConfig{
		builder: b, profile: profile, options: opts, baseConfig: b.rootConfig,
		modelConfig: modelCfg, promptCtx: promptCtx, turn: b.budget,
		workspace: b.workspace, depth: b.depth, maxDepth: b.maxDepth,
		visited: visited, readOnly: readOnly,
	})
	if err != nil {
		return nil, err
	}
	agentName := strings.TrimSpace(profile.ID)
	if agentName == "" {
		agentName = "chichi_agent"
	}
	description := strings.TrimSpace(profile.Description)
	if description == "" {
		description = strings.TrimSpace(profile.Name)
	}
	if description == "" {
		description = "ChiChi agent"
	}
	maxTools := input.MaxToolCalls
	if maxTools <= 0 || maxTools > 64 {
		maxTools = 16
	}
	return &adk.Plan{
		AppName: "chichi", AgentName: agentName, Description: description,
		Instruction: system, Model: adapter, DynamicTools: toolState.dynamicTools,
		Input: inputContent, UserID: b.workspace, RunID: b.runID, TraceID: b.traceID,
		ReadOnly: readOnly, MaxToolCalls: maxTools, ToolTimeout: 30 * time.Second,
		Budget: promptCtx.budget, Counter: promptCtx.counter, InputLimit: inputLimit,
		MaxRequestBytes: tokenizer.HardMaxRequestBytes, RequireTerminal: true,
		ConsumeModelCall: b.budget.Consume,
	}, nil
}

func adkInputContent(text string, attachments []gateways.Attachment, providerType string) (*genai.Content, error) {
	parts := []*genai.Part{genai.NewPartFromText(text)}
	if len(attachments) > 0 {
		a := attachments[0]
		if len(a.Bytes) == 0 || len(a.Bytes) > gateways.MaxAttachment {
			return nil, errors.New("invalid ADK attachment")
		}
		switch a.Kind {
		case "image":
			parts = append(parts, genai.NewPartFromBytes(a.Bytes, a.MIME))
		case "document":
			if providerType != string(providers.TypeGemini) {
				return nil, errors.New("ADK document attachments require a Gemini provider")
			}
			parts = append(parts, genai.NewPartFromBytes(a.Bytes, a.MIME))
		default:
			return nil, errors.New("unsupported ADK attachment")
		}
	}
	return genai.NewContentFromParts(parts, genai.RoleUser), nil
}

func recordADKProviderResult(result providers.RouteResult, profile Profile, options RunOptions, metrics *runMetrics) {
	agentID := profile.ID
	if agentID == "" {
		agentID = "default"
	}
	if options.Trace != nil {
		for i, attempt := range result.Attempts {
			status := "failed"
			if attempt.Success {
				status = "completed"
			}
			options.Trace(TraceStep{
				Agent: agentID, Provider: attempt.Provider, ProviderID: attempt.ProviderID,
				Model: attempt.Model, Tool: "model_call", DurationMS: attempt.DurationMS,
				Runtime: agentruntime.RuntimeADK, Status: status, Error: string(attempt.ErrorKind),
				Attempt: i + 1, Fallback: i > 0,
				InputTokens: attempt.Usage.InputTokens, OutputTokens: attempt.Usage.OutputTokens,
				CachedTokens: attempt.Usage.CachedTokens, CostMicroUSD: attempt.CostMicro,
				CostReported: attempt.Success && !attempt.Estimated,
			})
		}
	}
	if metrics != nil {
		metrics.addRouteResult(result)
	}
}

func (s *adkTurnToolState) runChildTurn(ctx context.Context, builder *adkTurnBuilder, workspace, runID, traceID string) (agentruntime.RunResult, error) {
	question := strings.TrimSpace(builder.question)
	if question == "" {
		question = "continue"
	}
	input := agentruntime.RunInput{
		Workspace: workspace, RunID: runID, TraceID: traceID,
		Input: question,
	}
	inMemory := adksession.InMemoryService()
	native := adk.NewNative(inMemory, builder.buildPlan)
	return native.Run(ctx, input)
}
