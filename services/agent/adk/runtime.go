// Package adk implements ChiChi's sole Google ADK for Go orchestration
// runtime. ADK's llmagent and runner own the model/tool loop; ChiChi supplies
// platform policy, model adapters, authorized tools, bounded context and
// encrypted session persistence.
package adk

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	agentcontext "app/services/agent/context"
	"app/services/agent/providers"
	agentruntime "app/services/agent/runtime"
	"app/services/agent/tokenizer"
	"app/services/observability"

	"google.golang.org/adk/agent"
	"google.golang.org/adk/agent/llmagent"
	adkmodel "google.golang.org/adk/model"
	"google.golang.org/adk/runner"
	adksession "google.golang.org/adk/session"
	"google.golang.org/adk/tool"
	"google.golang.org/genai"
)

var (
	ErrModelCallLimit    = errors.New("ADK model call budget exhausted")
	ErrToolCallLimit     = errors.New("ADK tool call budget exhausted")
	ErrHumanHandoff      = errors.New("agent requested human handoff")
	ErrDuplicateToolCall = errors.New("duplicate ADK tool call")
	ErrToolDenied        = errors.New("ADK tool execution denied")
	ErrNoTerminalTool    = errors.New("ADK agent did not conclude with a configured terminal tool")
)

// ToolCall is the typed, bounded invocation record passed to a ChiChi tool.
type ToolCall struct {
	ID           string         `json:"id"`
	Name         string         `json:"name"`
	Arguments    map[string]any `json:"-"`
	ArgumentsRaw []byte         `json:"-"`
	InvocationID string         `json:"invocation_id,omitempty"`
	UserID       string         `json:"user_id,omitempty"`
	SessionID    string         `json:"session_id,omitempty"`
	Workspace    string         `json:"workspace,omitempty"`
	RunID        string         `json:"run_id,omitempty"`
	TraceID      string         `json:"trace_id,omitempty"`
	ReadOnly     bool           `json:"read_only,omitempty"`
}

// ToolHandler executes an authorized tool and returns a bounded result map.
type ToolHandler func(ctx context.Context, call ToolCall) (map[string]any, error)

// ToolAuthorizer is an additional fail-closed authorization check evaluated
// immediately before a tool handler runs.
type ToolAuthorizer func(ctx context.Context, call ToolCall) error

// ToolSpec describes one native ADK tool backed by an existing ChiChi service.
type ToolSpec struct {
	Name        string
	Description string
	Parameters  map[string]any
	Handler     ToolHandler
	Authorize   ToolAuthorizer
	SideEffect  bool
	// Terminal tools end the ADK invocation and capture result["output"] as
	// the final ChiChi response (for example respond, finish or handoff).
	Terminal bool
}

// StepInfo is supplied to DynamicTools before each model call.
type StepInfo struct {
	ModelCalls int
	ToolCalls  int
}

// Plan is the per-turn native ADK configuration built from ChiChi's agent
// profile, provider and tool allowlist.
type Plan struct {
	AppName          string
	AgentName        string
	Description      string
	Instruction      string
	Model            adkmodel.LLM
	Tools            []ToolSpec
	DynamicTools     func(StepInfo) []ToolSpec
	Input            *genai.Content
	UserID           string
	SessionID        string
	RunID            string
	TraceID          string
	ReadOnly         bool
	MaxModelCalls    int
	MaxToolCalls     int
	ToolTimeout      time.Duration
	Budget           agentcontext.Budget
	Counter          agentcontext.TokenCounter
	InputLimit       int
	MaxRequestBytes  int
	RequireTerminal  bool
	ConsumeModelCall func() error
}

// Builder creates a native ADK plan for one runtime invocation.
type Builder func(ctx context.Context, input agentruntime.RunInput) (*Plan, error)

// Native implements the shared ChiChi Runtime contract using Google ADK's
// llmagent and runner. It never invokes a legacy shared-executor loop.
type Native struct {
	Sessions adksession.Service
	Prepare  Builder
}

func NewNative(sessions adksession.Service, prepare Builder) *Native {
	return &Native{Sessions: sessions, Prepare: prepare}
}

func (n *Native) Name() string { return agentruntime.RuntimeADK }

type runState struct {
	plan            *Plan
	counter         agentcontext.TokenCounter
	budget          agentcontext.Budget
	inputLimit      int
	maxOutputTokens int
	maxRequestBytes int
	maxModelCalls   int
	maxToolCalls    int
	toolTimeout     time.Duration
	modelCalls      atomic.Int64
	toolCalls       atomic.Int64
	fatalMu         sync.Mutex
	fatalErr        error
	handoff         bool
	terminalOutput  string
	terminalSet     bool
	toolMu          sync.Mutex
	seenCalls       map[string]bool
	sideEffects     map[string]map[string]any
}

func (n *Native) Run(ctx context.Context, input agentruntime.RunInput) (agentruntime.RunResult, error) {
	result := agentruntime.RunResult{
		Runtime: agentruntime.RuntimeADK, Status: agentruntime.StatusFailed,
		StartedAt: time.Now().UTC(),
	}
	if input.RunID == "" {
		input.RunID = newRuntimeID()
	}
	if input.TraceID == "" {
		input.TraceID = newRuntimeID()
	}
	result.RunID, result.TraceID = input.RunID, input.TraceID
	if err := input.Validate(); err != nil {
		result.Error = &agentruntime.RunError{Class: "validation", Message: err.Error()}
		result.EndedAt = time.Now().UTC()
		return result, err
	}
	if n == nil || n.Sessions == nil || n.Prepare == nil {
		err := errors.New("ADK runtime is not configured")
		result.Error = &agentruntime.RunError{Class: "configuration", Message: err.Error()}
		result.EndedAt = time.Now().UTC()
		return result, err
	}
	runCtx := ctx
	cancel := func() {}
	if input.Timeout > 0 {
		runCtx, cancel = context.WithTimeout(ctx, input.Timeout)
	}
	defer cancel()

	plan, err := n.Prepare(runCtx, input)
	if err != nil {
		result.Error = classifyRunError(runCtx, err)
		result.EndedAt = time.Now().UTC()
		return result, err
	}
	if err := validatePlan(plan); err != nil {
		result.Error = &agentruntime.RunError{Class: "configuration", Message: err.Error()}
		result.EndedAt = time.Now().UTC()
		return result, err
	}
	planCopy := *plan
	if planCopy.RunID == "" {
		planCopy.RunID = input.RunID
	}
	if planCopy.TraceID == "" {
		planCopy.TraceID = input.TraceID
	}
	if planCopy.UserID == "" {
		planCopy.UserID = input.Workspace
	}
	plan = &planCopy
	state := newRunState(plan, input)
	tools, toolsets, err := state.buildTools()
	if err != nil {
		result.Error = &agentruntime.RunError{Class: "configuration", Message: err.Error()}
		result.EndedAt = time.Now().UTC()
		return result, err
	}
	rootAgent, err := llmagent.New(llmagent.Config{
		Name:        plan.AgentName,
		Description: plan.Description,
		Instruction: plan.Instruction,
		InstructionProvider: func(agent.ReadonlyContext) (string, error) {
			return plan.Instruction, nil
		},
		Model:    plan.Model,
		Tools:    tools,
		Toolsets: toolsets,
		BeforeModelCallbacks: []llmagent.BeforeModelCallback{
			state.beforeModel,
		},
	})
	if err != nil {
		result.Error = &agentruntime.RunError{Class: "configuration", Message: err.Error()}
		result.EndedAt = time.Now().UTC()
		return result, err
	}
	appName := strings.TrimSpace(plan.AppName)
	if appName == "" {
		appName = "chichi"
	}
	sessionService := &turnSessionTracker{Service: n.Sessions}
	r, err := runner.New(runner.Config{
		AppName: appName, Agent: rootAgent, SessionService: sessionService, AutoCreateSession: true,
	})
	if err != nil {
		result.Error = &agentruntime.RunError{Class: "configuration", Message: err.Error()}
		result.EndedAt = time.Now().UTC()
		return result, err
	}
	userID := strings.TrimSpace(plan.UserID)
	if userID == "" {
		userID = strings.TrimSpace(input.Workspace)
	}
	if userID == "" {
		userID = "default"
	}
	sessionID := strings.TrimSpace(plan.SessionID)
	if sessionID == "" {
		sessionID = strings.TrimSpace(input.ConversationID)
	}
	if sessionID == "" {
		sessionID = input.RunID
	}
	if len(userID) > 128 || len(sessionID) > 128 {
		err := errors.New("invalid ADK session scope")
		result.Error = &agentruntime.RunError{Class: "validation", Message: err.Error()}
		result.EndedAt = time.Now().UTC()
		return result, err
	}
	commitSession := func() error {
		commitCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		return sessionService.Commit(commitCtx)
	}
	content := plan.Input
	if content == nil {
		content = genai.NewContentFromText(input.Input, genai.RoleUser)
	}
	result.Status = agentruntime.StatusRunning
	var finalEvent *adksession.Event
	eventCount := 0
	var usage agentruntime.Usage
	var runErr error
	for event, eventErr := range r.Run(runCtx, userID, sessionID, content, agent.RunConfig{StreamingMode: agent.StreamingModeNone}) {
		if eventErr != nil {
			runErr = eventErr
			break
		}
		if event == nil {
			continue
		}
		eventCount++
		if event.LLMResponse.ErrorCode != "" || event.LLMResponse.ErrorMessage != "" {
			message := event.LLMResponse.ErrorMessage
			if message == "" {
				message = event.LLMResponse.ErrorCode
			}
			runErr = errors.New("ADK model error: " + message)
			break
		}
		if meta := event.LLMResponse.UsageMetadata; meta != nil {
			usage.InputTokens += int64(meta.PromptTokenCount)
			usage.OutputTokens += int64(meta.CandidatesTokenCount)
			usage.CachedTokens += int64(meta.CachedContentTokenCount)
		}
		if event.IsFinalResponse() {
			finalEvent = event
		}
	}
	result.Metadata = map[string]any{
		"adk_orchestrator": "google.golang.org/adk/runner",
		"adk_session_id":   sessionID,
		"adk_agent":        plan.AgentName,
		"adk_events":       eventCount,
		"adk_model_calls":  state.modelCalls.Load(),
		"adk_tool_calls":   state.toolCalls.Load(),
		"adk_model":        plan.Model.Name(),
	}
	if finalEvent != nil {
		result.Metadata["adk_event_id"] = finalEvent.ID
	}
	result.Usage = usage
	if fatal := state.fatalError(); fatal != nil && runErr == nil {
		runErr = fatal
	}
	if state.handoff && runErr == nil {
		runErr = ErrHumanHandoff
	}
	if runErr != nil {
		// Human handoff is an intentional pause and its session state must be
		// persisted. Every other failed attempt is discarded before returning.
		if state.handoff || errors.Is(runErr, ErrHumanHandoff) {
			if commitErr := commitSession(); commitErr != nil {
				runErr = fmt.Errorf("%w (ADK handoff session commit failed: %v)", runErr, commitErr)
			}
		}
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) || errors.Is(runErr, context.DeadlineExceeded) {
			runErr = context.DeadlineExceeded
		} else if errors.Is(runCtx.Err(), context.Canceled) || errors.Is(runErr, context.Canceled) {
			runErr = context.Canceled
		}
		result.Status = agentruntime.StatusFailed
		result.Output = ""
		result.Error = classifyRunError(runCtx, runErr)
		result.EndedAt = time.Now().UTC()
		return result, runErr
	}
	if state.terminalSet {
		result.Output = state.terminalOutput
	} else {
		if plan.RequireTerminal {
			runErr = ErrNoTerminalTool
			result.Status = agentruntime.StatusFailed
			result.Error = classifyRunError(runCtx, runErr)
			result.EndedAt = time.Now().UTC()
			return result, runErr
		}
		if finalEvent == nil {
			runErr = errors.New("ADK runtime produced no final response")
			result.Status = agentruntime.StatusFailed
			result.Error = classifyRunError(runCtx, runErr)
			result.EndedAt = time.Now().UTC()
			return result, runErr
		}
		result.Output = finalModelText(finalEvent)
		if strings.TrimSpace(result.Output) == "" {
			runErr = errors.New("ADK runtime produced an empty final response")
			result.Status = agentruntime.StatusFailed
			result.Error = classifyRunError(runCtx, runErr)
			result.EndedAt = time.Now().UTC()
			return result, runErr
		}
	}
	if commitErr := commitSession(); commitErr != nil {
		result.Status = agentruntime.StatusFailed
		result.Output = ""
		result.Error = classifyRunError(runCtx, commitErr)
		result.EndedAt = time.Now().UTC()
		return result, commitErr
	}
	if runes := []rune(result.Output); len(runes) > 12000 {
		result.Output = string(runes[:12000])
	}
	result.Status = agentruntime.StatusCompleted
	result.EndedAt = time.Now().UTC()
	return result, nil
}

func validatePlan(plan *Plan) error {
	if plan == nil {
		return errors.New("ADK plan is required")
	}
	if strings.TrimSpace(plan.AgentName) == "" || plan.AgentName == "user" {
		return errors.New("ADK agent name is required")
	}
	if strings.TrimSpace(plan.Instruction) == "" {
		return errors.New("ADK trusted instruction is required")
	}
	if plan.Model == nil {
		return errors.New("ADK model adapter is required")
	}
	if plan.DynamicTools == nil && len(plan.Tools) == 0 {
		return errors.New("ADK tools or dynamic tool provider required")
	}
	return nil
}

func newRunState(plan *Plan, input agentruntime.RunInput) *runState {
	counter := plan.Counter
	if counter == nil {
		counter = tokenizer.Resolve("", "").Counter
	}
	budget := plan.Budget
	if budget == (agentcontext.Budget{}) {
		budget = agentcontext.DefaultBudget()
	}
	inputLimit := plan.InputLimit
	if inputLimit <= 0 {
		inputLimit = budget.TotalTokens - budget.ReservedResponseTokens - budget.SafetyMarginTokens
		if inputLimit <= 0 {
			inputLimit = 1
		}
	}
	maxBytes := plan.MaxRequestBytes
	if maxBytes <= 0 || maxBytes > tokenizer.HardMaxRequestBytes {
		maxBytes = tokenizer.HardMaxRequestBytes
	}
	maxModel := plan.MaxModelCalls
	if maxModel <= 0 && plan.ConsumeModelCall == nil {
		maxModel = 5
	}
	if maxModel > 64 {
		maxModel = 64
	}
	maxTools := plan.MaxToolCalls
	if maxTools <= 0 {
		maxTools = 16
	}
	if maxTools > 64 {
		maxTools = 64
	}
	toolTimeout := plan.ToolTimeout
	if toolTimeout <= 0 || toolTimeout > 2*time.Minute {
		toolTimeout = 30 * time.Second
	}
	return &runState{
		plan: plan, counter: counter, budget: budget, inputLimit: inputLimit,
		maxOutputTokens: budget.ReservedResponseTokens, maxRequestBytes: maxBytes,
		maxModelCalls: maxModel, maxToolCalls: maxTools, toolTimeout: toolTimeout,
		seenCalls: map[string]bool{}, sideEffects: map[string]map[string]any{},
	}
}

func (s *runState) setFatal(err error) {
	if err == nil {
		return
	}
	s.fatalMu.Lock()
	if s.fatalErr == nil {
		s.fatalErr = err
	}
	s.fatalMu.Unlock()
}

func (s *runState) fatalError() error {
	s.fatalMu.Lock()
	defer s.fatalMu.Unlock()
	return s.fatalErr
}

func (s *runState) beforeModel(ctx agent.CallbackContext, req *adkmodel.LLMRequest) (*adkmodel.LLMResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if existing := s.fatalError(); existing != nil {
		return nil, existing
	}
	calls := s.modelCalls.Add(1)
	if s.plan.ConsumeModelCall != nil {
		if err := s.plan.ConsumeModelCall(); err != nil {
			s.setFatal(err)
			return nil, err
		}
		if calls > 64 {
			s.setFatal(ErrModelCallLimit)
			return nil, ErrModelCallLimit
		}
	} else if s.maxModelCalls > 0 && calls > int64(s.maxModelCalls) {
		s.setFatal(ErrModelCallLimit)
		return nil, ErrModelCallLimit
	}
	if req == nil {
		s.setFatal(agentcontext.ErrContextOverflow)
		return nil, agentcontext.ErrContextOverflow
	}
	if req.Config == nil {
		req.Config = &genai.GenerateContentConfig{}
	}
	if s.maxOutputTokens > 0 {
		maxOut := s.maxOutputTokens
		if maxOut > 200000 {
			maxOut = 200000
		}
		req.Config.MaxOutputTokens = int32(maxOut)
	}
	if err := s.fitRequest(req); err != nil {
		s.setFatal(err)
		return nil, err
	}
	return nil, nil
}

type requestEnvelope struct {
	System   string           `json:"system,omitempty"`
	Contents []*genai.Content `json:"contents,omitempty"`
	Tools    []*genai.Tool    `json:"tools,omitempty"`
	Model    string           `json:"model,omitempty"`
}

func (s *runState) serializedSize(req *adkmodel.LLMRequest) (int, int, error) {
	env := requestEnvelope{Model: req.Model}
	if req.Config != nil {
		env.System = contentText(req.Config.SystemInstruction)
		env.Tools = req.Config.Tools
	}
	env.Contents = req.Contents
	raw, extraTokens, originalBytes, err := agentcontext.BudgetJSON(env)
	if err != nil {
		return 0, 0, errors.New("invalid ADK model request")
	}
	return originalBytes, s.counter.Count(string(raw)) + extraTokens, nil
}

func (s *runState) requestFits(req *adkmodel.LLMRequest) error {
	originalBytes, count, err := s.serializedSize(req)
	if err != nil {
		return err
	}
	if originalBytes > s.maxRequestBytes {
		return tokenizer.ErrRequestTooLarge
	}
	if s.inputLimit > 0 && count > s.inputLimit {
		return agentcontext.ErrContextOverflow
	}
	return nil
}

func (s *runState) fitRequest(req *adkmodel.LLMRequest) error {
	err := s.requestFits(req)
	if err == nil {
		return nil
	}
	if !errors.Is(err, agentcontext.ErrContextOverflow) && !errors.Is(err, tokenizer.ErrRequestTooLarge) {
		return err
	}
	groups := groupContents(req.Contents)
	if len(groups) <= 1 {
		return agentcontext.ErrContextOverflow
	}
	for keep := len(groups) - 1; keep >= 1; keep-- {
		var candidate []*genai.Content
		for _, group := range groups[len(groups)-keep:] {
			candidate = append(candidate, group...)
		}
		original := req.Contents
		req.Contents = candidate
		if s.requestFits(req) == nil {
			return nil
		}
		req.Contents = original
	}
	return agentcontext.ErrContextOverflow
}

func groupContents(contents []*genai.Content) [][]*genai.Content {
	groups := [][]*genai.Content{}
	current := []*genai.Content{}
	for _, content := range contents {
		if content == nil {
			continue
		}
		if len(current) > 0 && isUserPromptContent(content) {
			groups = append(groups, current)
			current = []*genai.Content{}
		}
		current = append(current, content)
	}
	if len(current) > 0 {
		groups = append(groups, current)
	}
	return groups
}

func isUserPromptContent(content *genai.Content) bool {
	if content == nil || content.Role != genai.RoleUser {
		return false
	}
	hasText := false
	for _, part := range content.Parts {
		if part == nil {
			continue
		}
		if part.FunctionResponse != nil {
			return false
		}
		if part.Text != "" {
			hasText = true
		}
	}
	return hasText
}

func contentText(content *genai.Content) string {
	if content == nil {
		return ""
	}
	parts := make([]string, 0, len(content.Parts))
	for _, part := range content.Parts {
		if part != nil && part.Text != "" && !part.Thought {
			parts = append(parts, part.Text)
		}
	}
	return strings.Join(parts, "\n")
}

func finalModelText(event *adksession.Event) string {
	if event == nil || event.LLMResponse.Content == nil {
		return ""
	}
	parts := []string{}
	for _, part := range event.LLMResponse.Content.Parts {
		if part != nil && part.Text != "" && !part.Thought {
			parts = append(parts, part.Text)
		}
	}
	return strings.TrimSpace(strings.Join(parts, ""))
}

type dynamicToolset struct {
	state *runState
}

func (d *dynamicToolset) Name() string { return "chichi_tools" }

func (d *dynamicToolset) Tools(_ agent.ReadonlyContext) ([]tool.Tool, error) {
	if d == nil || d.state == nil || d.state.plan == nil {
		return nil, nil
	}
	info := StepInfo{
		ModelCalls: int(d.state.modelCalls.Load()),
		ToolCalls:  int(d.state.toolCalls.Load()),
	}
	specs := d.state.plan.Tools
	if d.state.plan.DynamicTools != nil {
		specs = d.state.plan.DynamicTools(info)
	}
	out := make([]tool.Tool, 0, len(specs))
	seen := map[string]bool{}
	for _, spec := range specs {
		if err := validateToolSpec(spec); err != nil {
			return nil, err
		}
		if seen[spec.Name] {
			return nil, fmt.Errorf("duplicate ADK tool %q", spec.Name)
		}
		seen[spec.Name] = true
		out = append(out, &nativeTool{spec: spec, state: d.state})
	}
	return out, nil
}

func validateToolSpec(spec ToolSpec) error {
	if strings.TrimSpace(spec.Name) == "" || len(spec.Name) > 64 {
		return errors.New("invalid ADK tool name")
	}
	if len(spec.Description) > 1200 || spec.Parameters == nil || spec.Handler == nil {
		return fmt.Errorf("invalid ADK tool %q", spec.Name)
	}
	return nil
}

func (s *runState) buildTools() ([]tool.Tool, []tool.Toolset, error) {
	if s.plan.DynamicTools != nil {
		return nil, []tool.Toolset{&dynamicToolset{state: s}}, nil
	}
	seen := map[string]bool{}
	out := make([]tool.Tool, 0, len(s.plan.Tools))
	for _, spec := range s.plan.Tools {
		if err := validateToolSpec(spec); err != nil {
			return nil, nil, err
		}
		if seen[spec.Name] {
			return nil, nil, fmt.Errorf("duplicate ADK tool %q", spec.Name)
		}
		seen[spec.Name] = true
		out = append(out, &nativeTool{spec: spec, state: s})
	}
	return out, nil, nil
}

// nativeTool exposes a ChiChi ToolSpec through ADK's native function-tool
// interfaces.
type nativeTool struct {
	spec  ToolSpec
	state *runState
}

func (t *nativeTool) Name() string        { return t.spec.Name }
func (t *nativeTool) Description() string { return t.spec.Description }
func (t *nativeTool) IsLongRunning() bool { return false }

func (t *nativeTool) Declaration() *genai.FunctionDeclaration {
	return &genai.FunctionDeclaration{
		Name:                 t.spec.Name,
		Description:          t.spec.Description,
		ParametersJsonSchema: t.spec.Parameters,
	}
}

// ProcessRequest implements ADK's request processor interface without using
// ADK's internal package, keeping ChiChi independent of internal APIs.
func (t *nativeTool) ProcessRequest(ctx agent.ToolContext, req *adkmodel.LLMRequest) error {
	if req == nil {
		return errors.New("nil ADK LLM request")
	}
	if req.Tools == nil {
		req.Tools = make(map[string]any)
	}
	if _, exists := req.Tools[t.Name()]; exists {
		return fmt.Errorf("duplicate ADK tool %q", t.Name())
	}
	req.Tools[t.Name()] = t
	if req.Config == nil {
		req.Config = &genai.GenerateContentConfig{}
	}
	decl := t.Declaration()
	var functionTool *genai.Tool
	for _, candidate := range req.Config.Tools {
		if candidate != nil && candidate.FunctionDeclarations != nil {
			functionTool = candidate
			break
		}
	}
	if functionTool == nil {
		req.Config.Tools = append(req.Config.Tools, &genai.Tool{
			FunctionDeclarations: []*genai.FunctionDeclaration{decl},
		})
	} else {
		functionTool.FunctionDeclarations = append(functionTool.FunctionDeclarations, decl)
	}
	return nil
}

func (t *nativeTool) Run(ctx agent.ToolContext, args any) (map[string]any, error) {
	if ctx == nil {
		return nil, errors.New("nil ADK tool context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	argMap, ok := args.(map[string]any)
	if !ok {
		return t.fail(ctx, errors.New("invalid tool arguments"))
	}
	rawArgs, err := json.Marshal(argMap)
	if err != nil || len(rawArgs) > 32000 {
		return t.fail(ctx, errors.New("invalid tool arguments"))
	}
	t.state.toolMu.Lock()
	defer t.state.toolMu.Unlock()

	if existing := t.state.fatalError(); existing != nil {
		ctx.Actions().SkipSummarization = true
		return nil, existing
	}
	calls := t.state.toolCalls.Add(1)
	if calls > int64(t.state.maxToolCalls) {
		return t.fail(ctx, ErrToolCallLimit)
	}
	callID := strings.TrimSpace(ctx.FunctionCallID())
	if callID == "" {
		return t.fail(ctx, errors.New("missing ADK function call ID"))
	}
	if t.state.seenCalls[callID] {
		return t.fail(ctx, ErrDuplicateToolCall)
	}
	t.state.seenCalls[callID] = true
	call := ToolCall{
		ID: callID, Name: t.spec.Name, Arguments: cloneMap(argMap), ArgumentsRaw: append([]byte(nil), rawArgs...),
		InvocationID: ctx.InvocationID(), UserID: ctx.UserID(), SessionID: ctx.SessionID(),
		Workspace: t.state.plan.UserID, RunID: t.state.plan.RunID, TraceID: t.state.plan.TraceID,
		ReadOnly: t.state.plan.ReadOnly,
	}
	if t.spec.Authorize != nil {
		if err := t.spec.Authorize(ctx, call); err != nil {
			return t.fail(ctx, fmt.Errorf("%w: %v", ErrToolDenied, err))
		}
	}
	if t.state.plan.ReadOnly && t.spec.SideEffect {
		return t.fail(ctx, fmt.Errorf("%w: read-only execution", ErrToolDenied))
	}
	idempotencyKey := t.spec.Name + "\x00" + string(rawArgs)
	if t.spec.SideEffect {
		if cached, ok := t.state.sideEffects[idempotencyKey]; ok {
			return cached, nil
		}
	}
	var callCtx context.Context = ctx
	cancel := func() {}
	if t.state.toolTimeout > 0 {
		callCtx, cancel = context.WithTimeout(ctx, t.state.toolTimeout)
	}
	defer cancel()
	result, runErr := t.spec.Handler(callCtx, call)
	if runErr != nil {
		if errors.Is(runErr, ErrHumanHandoff) {
			t.state.handoff = true
			return t.fail(ctx, ErrHumanHandoff)
		}
		if errors.Is(runErr, context.DeadlineExceeded) || errors.Is(callCtx.Err(), context.DeadlineExceeded) {
			return t.fail(ctx, context.DeadlineExceeded)
		}
		if errors.Is(runErr, context.Canceled) || errors.Is(callCtx.Err(), context.Canceled) {
			return t.fail(ctx, context.Canceled)
		}
		return t.fail(ctx, runErr)
	}
	if result == nil {
		result = map[string]any{}
	}
	if t.spec.Terminal {
		output, _ := result["output"].(string)
		if strings.TrimSpace(output) == "" {
			return t.fail(ctx, errors.New("terminal ADK tool returned an empty output"))
		}
		t.state.terminalOutput = output
		t.state.terminalSet = true
		ctx.Actions().SkipSummarization = true
	}
	if t.spec.SideEffect {
		t.state.sideEffects[idempotencyKey] = cloneMap(result)
	}
	return result, nil
}

func (t *nativeTool) fail(ctx agent.ToolContext, err error) (map[string]any, error) {
	t.state.setFatal(err)
	if ctx != nil && ctx.Actions() != nil {
		ctx.Actions().SkipSummarization = true
	}
	return nil, err
}

func cloneMap(src map[string]any) map[string]any {
	if src == nil {
		return map[string]any{}
	}
	out := make(map[string]any, len(src))
	for key, value := range src {
		out[key] = value
	}
	return out
}

func isInvalidModelOutput(err error) bool {
	var pe *providers.ProviderError
	return errors.As(err, &pe) && pe.Kind == providers.ErrModelOutput
}

func classifyRunError(ctx context.Context, err error) *agentruntime.RunError {
	class := "execution"
	retryable := false
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded):
		class, retryable = "timeout", true
	case errors.Is(ctx.Err(), context.Canceled) || errors.Is(err, context.Canceled):
		class = "cancelled"
	case errors.Is(err, ErrHumanHandoff) || strings.Contains(strings.ToLower(err.Error()), "handoff"):
		class = "human_approval"
	case providers.IsBudgetExhausted(err):
		class = "budget_exhausted"
	case isInvalidModelOutput(err):
		class = "validation"
	case errors.Is(err, ErrModelCallLimit) || errors.Is(err, ErrToolCallLimit) || errors.Is(err, agentcontext.ErrContextOverflow) ||
		errors.Is(err, tokenizer.ErrRequestTooLarge) || strings.Contains(strings.ToLower(err.Error()), "budget") || strings.Contains(strings.ToLower(err.Error()), "limit"):
		class = "limit"
	case errors.Is(err, ErrToolDenied) || errors.Is(err, ErrDuplicateToolCall) || strings.Contains(strings.ToLower(err.Error()), "denied") || strings.Contains(strings.ToLower(err.Error()), "permission"):
		class = "permission"
	case errors.Is(err, ErrNoTerminalTool) || strings.Contains(strings.ToLower(err.Error()), "validation") || strings.Contains(strings.ToLower(err.Error()), "invalid"):
		class = "validation"
	default:
		msg := strings.ToLower(err.Error())
		if strings.Contains(msg, "timeout") || strings.Contains(msg, "deadline") {
			class, retryable = "timeout", true
		} else if strings.Contains(msg, "cancel") {
			class = "cancelled"
		}
	}
	message := err.Error()
	message = observability.RedactString(message)
	if runes := []rune(message); len(runes) > 1000 {
		message = string(runes[:1000])
	}
	return &agentruntime.RunError{Class: class, Message: message, Retryable: retryable}
}

func newRuntimeID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return hex.EncodeToString([]byte(time.Now().UTC().Format(time.RFC3339Nano)))
	}
	return hex.EncodeToString(b)
}
