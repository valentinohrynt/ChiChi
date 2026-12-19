package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"app/services/agent/providers"
	"app/services/runtimeoptions"
)

func featureEnabled(key string) bool {
	return runtimeoptions.Get(key) == "true"
}

type unifiedRuntime struct {
	workspace string
	registry  *providers.Registry
	router    *providers.Router
	routes    map[string]providers.Route
	fallbacks bool
}

type unifiedModel struct {
	router        *providers.Router
	route         providers.Route
	modelOverride string
}

func loadUnifiedRuntime(ctx context.Context, workspace string) (*unifiedRuntime, error) {
	registry, err := providers.LoadRegistryForWorkspace(ctx, workspace)
	if err != nil {
		return nil, err
	}
	routes, err := providers.ListRoutesForWorkspace(ctx, workspace)
	if err != nil {
		return nil, err
	}
	indexed := make(map[string]providers.Route, len(routes))
	for _, route := range routes {
		indexed[route.ID] = route
	}
	return &unifiedRuntime{
		workspace: workspace,
		registry:  registry,
		router:    providers.NewRouter(registry),
		routes:    indexed,
		fallbacks: featureEnabled("CHICHI_MODEL_FALLBACK_ENABLED"),
	}, nil
}

func (u *unifiedRuntime) resolve(profile Profile) (*unifiedModel, error) {
	if u == nil {
		if profile.ProviderID != "" || profile.RouteID != "" {
			return nil, errors.New("unified provider registry is disabled")
		}
		return nil, nil
	}
	var route providers.Route
	var modelOverride string
	switch {
	case profile.RouteID != "":
		if profile.Provider != "" || profile.Key != "" || profile.Model != "" {
			return nil, errors.New("a model route manages its own provider and model")
		}
		found, ok := u.routes[profile.RouteID]
		if !ok {
			return nil, fmt.Errorf("model route %q not found", profile.RouteID)
		}
		if found.Workspace != "" && found.Workspace != u.workspace {
			return nil, fmt.Errorf("model route %q is not available in this workspace", profile.RouteID)
		}
		route = found
	case profile.ProviderID != "":
		if profile.Provider != "" || profile.Key != "" {
			return nil, errors.New("provider_id cannot be combined with legacy provider credentials")
		}
		resolved, err := u.registry.Resolve(profile.ProviderID)
		if err != nil {
			return nil, fmt.Errorf("configured provider %q is unavailable", profile.ProviderID)
		}
		cfg := resolved.Config()
		if !cfg.Enabled {
			return nil, fmt.Errorf("configured provider %q is disabled", profile.ProviderID)
		}
		if cfg.Workspace != "" && cfg.Workspace != u.workspace {
			return nil, fmt.Errorf("configured provider %q is not available in this workspace", profile.ProviderID)
		}
		route = providers.Route{ID: "agent-provider", Workspace: u.workspace, Primary: profile.ProviderID, MaxAttempts: 1}
		modelOverride = profile.Model
	default:
		if profile.Provider != "" || profile.Model != "" || profile.Key != "" {
			return nil, nil
		}
		found, ok := u.routes["default"]
		if !ok {
			return nil, nil
		}
		if found.Workspace != "" && found.Workspace != u.workspace {
			return nil, nil
		}
		route = found
	}
	if !u.fallbacks {
		route.Fallbacks = nil
	}
	route.Revision = ""
	if err := route.Validate(); err != nil {
		return nil, fmt.Errorf("invalid model route: %w", err)
	}
	return &unifiedModel{router: u.router, route: route, modelOverride: modelOverride}, nil
}

func (u *unifiedRuntime) primaryConfig(p *Profile) (providerName string, model string) {
	if u == nil {
		return "", ""
	}
	um, err := u.resolve(*p)
	if err != nil || um == nil {
		return "", ""
	}
	provider, err := u.registry.Resolve(um.route.Primary)
	if err != nil {
		return "", ""
	}
	cfg := provider.Config()
	model = cfg.Model
	if um.modelOverride != "" {
		model = um.modelOverride
	}
	return string(cfg.Type), model
}

func cloneNeutral(messages []providers.Message) []providers.Message {
	out := make([]providers.Message, len(messages))
	for i, message := range messages {
		out[i] = message
		if len(message.Images) > 0 {
			out[i].Images = append([]providers.Image(nil), message.Images...)
		}
		if len(message.ToolCalls) > 0 {
			out[i].ToolCalls = append([]providers.ToolCall(nil), message.ToolCalls...)
		}
	}
	return out
}

func completeViaProviders(ctx context.Context, d *dialogue, defs []definition, um *unifiedModel, profile Profile, options RunOptions) (Call, error) {
	var call Call
	if um == nil || um.router == nil {
		return call, errors.New("unified provider router unavailable")
	}
	for _, attachment := range options.Attachments {
		if attachment.Kind == "document" {
			return call, errors.New("unified providers do not support document attachments")
		}
	}
	req := providers.Request{
		Model:      um.modelOverride,
		Messages:   cloneNeutral(d.neutral),
		ToolChoice: "required",
		MaxTokens:  d.maxOutputTokens,
	}
	if req.MaxTokens <= 0 {
		req.MaxTokens = 2000
	}
	if len(defs) > 0 {
		req.Tools = make([]providers.ToolDefinition, 0, len(defs))
		for _, def := range defs {
			raw, err := json.Marshal(def.Parameters)
			if err != nil {
				return call, errors.New("invalid tool schema")
			}
			req.Tools = append(req.Tools, providers.ToolDefinition{Name: def.Name, Description: def.Description, Parameters: raw})
		}
	} else {
		req.ToolChoice = ""
	}
	if err := d.requestBudget.checkPayload(req); err != nil {
		return call, err
	}
	result, err := um.router.Complete(ctx, um.route, req)
	agentID := profile.ID
	if agentID == "" {
		agentID = "legacy"
	}
	for i, attempt := range result.Attempts {
		status := "failed"
		if attempt.Success {
			status = "completed"
		}
		step := TraceStep{
			Agent: agentID, Provider: attempt.Provider, ProviderID: attempt.ProviderID, Model: attempt.Model,
			Tool: "model_call", DurationMS: attempt.DurationMS, Runtime: options.runtimeName,
			Status: status, Error: string(attempt.ErrorKind), Attempt: i + 1, Fallback: i > 0,
			InputTokens: attempt.Usage.InputTokens, OutputTokens: attempt.Usage.OutputTokens,
			CachedTokens: attempt.Usage.CachedTokens, CostMicroUSD: attempt.CostMicro, CostReported: attempt.Success && !attempt.Estimated,
		}
		if options.Trace != nil {
			options.Trace(step)
		}
	}
	if options.metrics != nil {
		options.metrics.addRouteResult(result)
	}
	if err != nil {
		return call, err
	}
	if len(result.Response.ToolCalls) != 1 {
		return call, errors.New("expected exactly one tool call from provider")
	}
	tc := result.Response.ToolCalls[0]
	if strings.TrimSpace(tc.ID) == "" || strings.TrimSpace(tc.Name) == "" || len(tc.Arguments) == 0 || len(tc.Arguments) > 32000 || !json.Valid(tc.Arguments) {
		return call, errors.New("invalid tool call from provider")
	}
	call = Call{ID: tc.ID, Name: tc.Name, Args: append(json.RawMessage(nil), tc.Arguments...)}
	d.neutral = append(d.neutral, providers.Message{
		Role: "assistant", Content: result.Response.Content,
		ToolCalls: []providers.ToolCall{{ID: tc.ID, Name: tc.Name, Arguments: append(json.RawMessage(nil), tc.Arguments...)}},
	})
	return call, nil
}

// ValidateStudioIntegrations verifies runtime and unified-provider references
// before a Studio revision is published. Execution repeats the checks so a
// later flag or provider change cannot bypass them.
func ValidateStudioIntegrations(ctx context.Context, s StudioConfig, workspace string) error {
	if workspace == "" {
		workspace = "default"
	}
	needsADK := s.DefaultRuntime == "adk"
	needsProviders := false
	for _, p := range s.Agents {
		if p.Runtime == "adk" {
			needsADK = true
		}
		if p.ProviderID != "" || p.RouteID != "" {
			needsProviders = true
		}
	}
	if needsADK && !featureEnabled("CHICHI_ADK_ENABLED") {
		return errors.New("ADK runtime is disabled; enable CHICHI_ADK_ENABLED before selecting it")
	}
	if !needsProviders {
		return nil
	}
	if !featureEnabled("CHICHI_UNIFIED_PROVIDER_ENABLED") {
		return errors.New("unified provider registry is disabled; enable CHICHI_UNIFIED_PROVIDER_ENABLED")
	}
	stored, err := providers.ListStoredForWorkspace(ctx, workspace)
	if err != nil {
		return errors.New("provider registry unavailable")
	}
	providerByID := make(map[string]providers.Config, len(stored))
	for _, cfg := range stored {
		providerByID[cfg.ID] = cfg
	}
	routes, err := providers.ListRoutesForWorkspace(ctx, workspace)
	if err != nil {
		return errors.New("model routes unavailable")
	}
	routeByID := make(map[string]providers.Route, len(routes))
	for _, route := range routes {
		routeByID[route.ID] = route
	}
	requireProvider := func(id string) error {
		cfg, ok := providerByID[id]
		if !ok {
			return fmt.Errorf("configured provider %q not found", id)
		}
		if !cfg.Enabled {
			return fmt.Errorf("configured provider %q is disabled", id)
		}
		if cfg.Workspace != "" && cfg.Workspace != workspace {
			return fmt.Errorf("configured provider %q is outside this workspace", id)
		}
		return nil
	}
	for _, p := range s.Agents {
		if p.RouteID != "" {
			if p.Provider != "" || p.Key != "" || p.Model != "" {
				return fmt.Errorf("agent %q: a model route manages its own provider and model", p.ID)
			}
			route, ok := routeByID[p.RouteID]
			if !ok {
				return fmt.Errorf("agent %q: model route %q not found", p.ID, p.RouteID)
			}
			if route.Workspace != "" && route.Workspace != workspace {
				return fmt.Errorf("agent %q: model route %q is outside this workspace", p.ID, p.RouteID)
			}
			if err := route.Validate(); err != nil {
				return fmt.Errorf("agent %q: invalid model route: %v", p.ID, err)
			}
			if err := requireProvider(route.Primary); err != nil {
				return fmt.Errorf("agent %q: %v", p.ID, err)
			}
			for _, fallback := range route.Fallbacks {
				if err := requireProvider(fallback); err != nil {
					return fmt.Errorf("agent %q fallback: %v", p.ID, err)
				}
			}
		}
		if p.ProviderID != "" {
			if p.Provider != "" || p.Key != "" {
				return fmt.Errorf("agent %q: provider_id cannot be combined with legacy provider credentials", p.ID)
			}
			if err := requireProvider(p.ProviderID); err != nil {
				return fmt.Errorf("agent %q: %v", p.ID, err)
			}
		}
	}
	return nil
}
