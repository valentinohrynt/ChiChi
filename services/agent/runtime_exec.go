package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"app/services/agent/adk"
	"app/services/agent/providers"
	agentruntime "app/services/agent/runtime"
	"app/services/agent/runtime/native"
	"app/services/runtimeoptions"
)

type attemptRecord struct {
	Provider   string
	ProviderID string
	Model      string
	Success    bool
	ErrorKind  string
	Status     int
	DurationMS int64
	Usage      providers.Usage
	CostMicro  int64
	Estimated  bool
	Attempt    int
}

type runMetrics struct {
	mu             sync.Mutex
	inputTokens    int64
	outputTokens   int64
	cachedTokens   int64
	embeddingToken int64
	costMicro      int64
	estimated      bool
	provider       string
	providerID     string
	model          string
	fallbackUsed   bool
	attempts       []attemptRecord
	traces         []TraceStep
}

type stepSink struct {
	mu    sync.Mutex
	steps []agentruntime.Step
}

func (s *stepSink) add(step agentruntime.Step) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.steps = append(s.steps, step)
	s.mu.Unlock()
}

func (s *stepSink) snapshot() []agentruntime.Step {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]agentruntime.Step(nil), s.steps...)
}

func (m *runMetrics) addRouteResult(result providers.RouteResult) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, attempt := range result.Attempts {
		m.attempts = append(m.attempts, attemptRecord{
			Provider: attempt.Provider, ProviderID: attempt.ProviderID, Model: attempt.Model,
			Success: attempt.Success, ErrorKind: string(attempt.ErrorKind), Status: attempt.Status,
			DurationMS: attempt.DurationMS, Usage: attempt.Usage, CostMicro: attempt.CostMicro,
			Estimated: attempt.Estimated, Attempt: i + 1,
		})
		if attempt.Success {
			m.inputTokens += attempt.Usage.InputTokens
			m.outputTokens += attempt.Usage.OutputTokens
			m.cachedTokens += attempt.Usage.CachedTokens
			if attempt.Usage.HasReportedCost {
				m.costMicro += attempt.CostMicro
			} else {
				m.costMicro += attempt.CostMicro
				m.estimated = true
			}
			m.provider, m.providerID, m.model = attempt.Provider, attempt.ProviderID, attempt.Model
		}
	}
	if result.UsedProviderID != "" {
		m.providerID = result.UsedProviderID
		if result.Response.Provider != "" {
			m.provider = result.Response.Provider
		}
		if result.Response.Model != "" {
			m.model = result.Response.Model
		}
	}
	if result.FallbackUsed {
		m.fallbackUsed = true
	}
}

func (m *runMetrics) addTrace(step TraceStep) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.traces = append(m.traces, step)
	m.mu.Unlock()
}

func (m *runMetrics) snapshot() (agentruntime.Usage, []TraceStep, []attemptRecord, string, string, string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	usage := agentruntime.Usage{
		InputTokens: m.inputTokens, OutputTokens: m.outputTokens, CachedTokens: m.cachedTokens,
		EmbeddingTokens: m.embeddingToken, EstimatedCostUSD: m.costMicro,
	}
	if !m.estimated {
		usage.ReportedCostUSD = m.costMicro
		usage.HasReportedCost = m.costMicro > 0
	}
	return usage, append([]TraceStep(nil), m.traces...), append([]attemptRecord(nil), m.attempts...), m.provider, m.providerID, m.model, m.fallbackUsed
}

func (m *runMetrics) usage() agentruntime.Usage {
	usage, _, _, _, _, _, _ := m.snapshot()
	return usage
}

// Outcome is the detailed result of one agent turn. Run keeps the legacy
// (string, error) contract for existing callers.
type Outcome struct {
	Output       string
	RunID        string
	TraceID      string
	Runtime      string
	Provider     string
	ProviderID   string
	Model        string
	FallbackUsed bool
	Status       agentruntime.Status
	Usage        agentruntime.Usage
	Steps        []agentruntime.Step
	Result       agentruntime.RunResult
}

func sessionDigest(workspace, session string) string {
	sum := sha256.Sum256([]byte(workspace + "\x00" + session))
	return hex.EncodeToString(sum[:])
}

func runtimeHistory(history []Turn) []agentruntime.Turn {
	out := make([]agentruntime.Turn, 0, len(history)*2)
	for _, turn := range history {
		if turn.Customer != "" {
			out = append(out, agentruntime.Turn{Role: "user", Content: turn.Customer})
		}
		if turn.Assistant != "" {
			out = append(out, agentruntime.Turn{Role: "assistant", Content: turn.Assistant})
		}
	}
	return out
}

func turnsFromRuntime(history []agentruntime.Turn) []Turn {
	out := []Turn{}
	pending := ""
	for _, turn := range history {
		switch strings.ToLower(turn.Role) {
		case "assistant", "agent", "model":
			if pending != "" {
				out = append(out, Turn{Customer: pending, Assistant: turn.Content})
				pending = ""
			}
		default:
			if pending != "" {
				out = append(out, Turn{Customer: pending})
			}
			pending = turn.Content
		}
	}
	if pending != "" {
		out = append(out, Turn{Customer: pending})
	}
	return out
}

func effectiveRuntime(options RunOptions) (string, error) {
	selected := ""
	if options.Studio != nil {
		selected = options.Studio.Current.Runtime
		if selected == "" {
			selected = options.Studio.Config.DefaultRuntime
		}
	}
	if selected == "" {
		selected = agentruntime.RuntimeNative
		if featureEnabled("CHICHI_ADK_ENABLED") && featureEnabled("CHICHI_ADK_DEFAULT_RUNTIME") {
			selected = agentruntime.RuntimeADK
		}
	}
	switch selected {
	case agentruntime.RuntimeNative:
		return selected, nil
	case agentruntime.RuntimeADK:
		if !featureEnabled("CHICHI_ADK_ENABLED") {
			return "", errors.New("ADK runtime is disabled")
		}
		return selected, nil
	default:
		return "", fmt.Errorf("unsupported agent runtime %q", selected)
	}
}

func runtimeStepFromTrace(step TraceStep) agentruntime.Step {
	kind := "tool_call"
	switch step.Tool {
	case "model_call":
		kind = "model_call"
	case "delegate_agent", "consult_agents":
		kind = "delegation"
	}
	attributes := map[string]any{}
	if step.ProviderID != "" {
		attributes["provider_id"] = step.ProviderID
	}
	if step.Runtime != "" {
		attributes["runtime"] = step.Runtime
	}
	if step.Fallback {
		attributes["fallback"] = true
	}
	if step.Attempt > 0 {
		attributes["attempt"] = step.Attempt
	}
	if step.InputTokens > 0 {
		attributes["input_tokens"] = step.InputTokens
	}
	if step.OutputTokens > 0 {
		attributes["output_tokens"] = step.OutputTokens
	}
	if step.Error != "" {
		attributes["error"] = step.Error
	}
	status := step.Status
	if status == "" {
		status = "completed"
	}
	return agentruntime.Step{
		Type: kind, Name: step.Tool, Status: status, Provider: step.Provider, Model: step.Model,
		DurationMS: step.DurationMS, Attributes: attributes,
	}
}

// RunDetailed executes one turn through the selected runtime, applies unified
// provider routing when configured, and records traces when observability is
// enabled. The legacy Run wrapper delegates here.
func RunDetailed(ctx context.Context, c Config, question string, history []Turn, quote string, options RunOptions) (Outcome, error) {
	outcome := Outcome{Status: agentruntime.StatusFailed}
	selectedRuntime, err := effectiveRuntime(options)
	if err != nil {
		return outcome, err
	}
	workspace := strings.TrimSpace(options.Workspace)
	if workspace == "" {
		workspace = "default"
	}
	if len(workspace) > 64 {
		return outcome, errors.New("invalid workspace")
	}
	runID := options.RunID
	if runID == "" {
		runID, err = randomID()
		if err != nil {
			return outcome, err
		}
	}
	traceID := options.TraceID
	if traceID == "" {
		traceID, err = randomID()
		if err != nil {
			return outcome, err
		}
	}
	if len(runID) > 128 || len(traceID) > 64 {
		return outcome, errors.New("invalid run or trace ID")
	}
	if options.unified == nil && options.nextCall == nil && featureEnabled("CHICHI_UNIFIED_PROVIDER_ENABLED") {
		unified, err := loadUnifiedRuntime(ctx, workspace)
		if err != nil {
			return outcome, errors.New("unified provider registry unavailable")
		}
		options.unified = unified
	}
	metrics := &runMetrics{}
	options.metrics = metrics
	options.runtimeName = selectedRuntime
	options.RunID, options.TraceID = runID, traceID
	options.Workspace = workspace
	options.runtimeName = selectedRuntime
	profile := Profile{}
	if options.Studio != nil {
		profile = options.Studio.Current
	}
	sessionID := ""
	if options.SessionID != "" {
		sessionID = sessionDigest(workspace, options.SessionID)
	}
	input := agentruntime.RunInput{
		Workspace: workspace, ConversationID: sessionID, RunID: runID, TraceID: traceID,
		AgentID: profile.ID, AgentRevision: options.AgentRevision, Input: question, Quote: quote,
		History: runtimeHistory(history), Timeout: 100 * time.Second, ReadOnly: options.ReadOnly,
	}
	sink := &stepSink{}
	var traceMu sync.Mutex
	userTrace := options.Trace
	options.Trace = func(step TraceStep) {
		if step.Runtime == "" {
			step.Runtime = selectedRuntime
		}
		if step.Status == "" {
			if step.Tool == "provider_error" {
				step.Status = "failed"
			} else {
				step.Status = "completed"
			}
		}
		traceMu.Lock()
		metrics.addTrace(step)
		sink.add(runtimeStepFromTrace(step))
		if userTrace != nil {
			userTrace(step)
		}
		traceMu.Unlock()
	}
	executor := func(runCtx context.Context, runInput agentruntime.RunInput) (string, agentruntime.Usage, []agentruntime.Step, error) {
		opts := options
		output, runErr := runCore(runCtx, c, runInput.Input, turnsFromRuntime(runInput.History), runInput.Quote, opts)
		return output, metrics.usage(), nil, runErr
	}
	builder := &adkTurnBuilder{
		rootConfig: c, rootOptions: options, workspace: workspace, runID: runID, traceID: traceID,
		metrics: metrics, budget: newADKTurnBudget(callLimitFor(options)), maxDepth: depthLimitFor(options),
		depth: 0, visited: map[string]bool{}, question: question, history: history, quote: quote,
	}
	registry := agentruntime.NewRegistry(selectedRuntime)
	if err := registry.Register(native.New(executor)); err != nil {
		return outcome, err
	}
	if err := registry.Register(adk.NewNative(adk.NewDBSessionService(), builder.buildPlan)); err != nil {
		return outcome, err
	}
	runtimeImpl, err := registry.Resolve(selectedRuntime)
	if err != nil {
		return outcome, err
	}
	result, runErr := runtimeImpl.Run(withRetrievalTrace(ctx, traceID, runID, workspace), input)
	if result.Runtime == "" {
		result.Runtime = selectedRuntime
	}
	result.Metadata = mergeMetadata(result.Metadata, map[string]any{
		"runtime": selectedRuntime, "workspace": workspace, "agent_id": profile.ID,
	})
	if deployment := strings.TrimSpace(runtimeoptions.Get("CHICHI_DEPLOYMENT_ID")); deployment != "" {
		result.Metadata["deployment_id"] = deployment
	}
	collected := sink.snapshot()
	if len(result.Steps) > 0 {
		collected = append(collected, result.Steps...)
	}
	result.Steps = append([]agentruntime.Step{{Type: "runtime", Name: selectedRuntime, Status: string(result.Status), Attributes: map[string]any{"selected": selectedRuntime}}}, collected...)
	usage, traceSteps, attempts, providerName, providerID, model, fallbackUsed := metrics.snapshot()
	if result.Usage.TotalTokens() == 0 && (usage.TotalTokens() > 0 || usage.EstimatedCostUSD > 0 || usage.HasReportedCost) {
		result.Usage = usage
	}
	if model == "" {
		model = c.Model
	}
	if providerName == "" {
		providerName = c.Provider
	}
	if profile.ID != "" {
		result.Metadata["agent_id"] = profile.ID
	}
	result.Metadata["fallback_used"] = fallbackUsed
	if providerID != "" {
		result.Metadata["provider_id"] = providerID
	}
	if providerName != "" {
		result.Metadata["provider"] = providerName
	}
	if model != "" {
		result.Metadata["model"] = model
	}
	if runErr == nil && result.Status != agentruntime.StatusCompleted {
		runErr = errors.New("agent runtime did not complete")
	}
	if runErr != nil && result.Status == agentruntime.StatusFailed && result.Error != nil && result.Error.Class == "human_approval" && strings.Contains(strings.ToLower(result.Error.Message), "handoff") {
		if !errors.Is(runErr, ErrHumanHandoff) {
			runErr = ErrHumanHandoff
			result.Error = &agentruntime.RunError{Class: "human_approval", Message: ErrHumanHandoff.Error()}
		}
	}
	outcome = Outcome{
		Output: result.Output, RunID: result.RunID, TraceID: result.TraceID, Runtime: selectedRuntime,
		Provider: providerName, ProviderID: providerID, Model: model, FallbackUsed: fallbackUsed,
		Status: result.Status, Usage: result.Usage, Steps: result.Steps, Result: result,
	}
	recordExecutionTrace(ctx, workspace, profile, input, options.ParentSpanID, outcome, attempts, traceSteps, runErr)
	return outcome, runErr
}

func mergeMetadata(base map[string]any, extra map[string]any) map[string]any {
	out := map[string]any{}
	for key, value := range base {
		out[key] = value
	}
	for key, value := range extra {
		out[key] = value
	}
	return out
}
