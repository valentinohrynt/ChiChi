// Package runtime defines the shared execution contract for native ChiChi
// agents and the opt-in Google ADK runtime.
package runtime

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	RuntimeNative = "native"
	RuntimeADK    = "adk"
)

type Status string

const (
	StatusPending         Status = "pending"
	StatusRunning         Status = "running"
	StatusWaitingApproval Status = "waiting_approval"
	StatusPaused          Status = "paused"
	StatusCompleted       Status = "completed"
	StatusFailed          Status = "failed"
	StatusCancelled       Status = "cancelled"
	StatusExpired         Status = "expired"
)

func (s Status) Terminal() bool {
	switch s {
	case StatusCompleted, StatusFailed, StatusCancelled, StatusExpired:
		return true
	default:
		return false
	}
}

// Turn is a transcript entry passed into a runtime.
type Turn struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// RunInput is shared by both runtimes. Execution limits are explicit so a
// caller cannot accidentally create an unbounded delegation or tool loop.
type RunInput struct {
	Workspace       string            `json:"workspace,omitempty"`
	ConversationID  string            `json:"conversation_id,omitempty"`
	RunID           string            `json:"run_id,omitempty"`
	TraceID         string            `json:"trace_id,omitempty"`
	AgentID         string            `json:"agent_id,omitempty"`
	AgentRevision   string            `json:"agent_revision,omitempty"`
	WorkflowID      string            `json:"workflow_id,omitempty"`
	WorkflowVersion string            `json:"workflow_version,omitempty"`
	ProviderID      string            `json:"provider_id,omitempty"`
	Model           string            `json:"model,omitempty"`
	Input           string            `json:"input"`
	Quote           string            `json:"quote,omitempty"`
	History         []Turn            `json:"history,omitempty"`
	Variables       map[string]any    `json:"variables,omitempty"`
	Metadata        map[string]string `json:"metadata,omitempty"`
	Timeout         time.Duration     `json:"timeout,omitempty"`
	MaxToolCalls    int               `json:"max_tool_calls,omitempty"`
	MaxDelegations  int               `json:"max_delegations,omitempty"`
	MaxTokenBudget  int64             `json:"max_token_budget,omitempty"`
	MaxCostMicroUSD int64             `json:"max_cost_microusd,omitempty"`
	// ReadOnly prevents side-effecting tools when a runtime supports it
	// (playground, evaluation, shadow and debugger execution).
	ReadOnly bool `json:"read_only,omitempty"`
}

func (in RunInput) Validate() error {
	if strings.TrimSpace(in.Input) == "" || len(in.Input) > 64000 {
		return errors.New("runtime input is empty or too large")
	}
	if len(in.History) > 64 || in.Timeout < 0 || in.Timeout > 5*time.Minute {
		return errors.New("runtime history or timeout out of range")
	}
	if in.MaxToolCalls < 0 || in.MaxToolCalls > 64 || in.MaxDelegations < 0 || in.MaxDelegations > 8 || in.MaxTokenBudget < 0 || in.MaxCostMicroUSD < 0 {
		return errors.New("runtime limits out of range")
	}
	return nil
}

type Step struct {
	Type       string         `json:"type"`
	Name       string         `json:"name,omitempty"`
	Status     string         `json:"status,omitempty"`
	Provider   string         `json:"provider,omitempty"`
	Model      string         `json:"model,omitempty"`
	DurationMS int64          `json:"duration_ms,omitempty"`
	Attributes map[string]any `json:"attributes,omitempty"`
}

type Usage struct {
	InputTokens      int64 `json:"input_tokens"`
	OutputTokens     int64 `json:"output_tokens"`
	CachedTokens     int64 `json:"cached_tokens,omitempty"`
	EmbeddingTokens  int64 `json:"embedding_tokens,omitempty"`
	EstimatedCostUSD int64 `json:"estimated_cost_microusd,omitempty"`
	ReportedCostUSD  int64 `json:"reported_cost_microusd,omitempty"`
	HasReportedCost  bool  `json:"has_reported_cost,omitempty"`
}

func (u Usage) TotalTokens() int64 {
	return u.InputTokens + u.OutputTokens + u.CachedTokens + u.EmbeddingTokens
}

// RunError is the shared error classification returned inside failed results.
type RunError struct {
	Class     string `json:"class"`
	Message   string `json:"message"`
	Retryable bool   `json:"retryable"`
}

// RunResult is the shared result shape across runtimes.
type RunResult struct {
	RunID      string         `json:"run_id"`
	TraceID    string         `json:"trace_id"`
	Runtime    string         `json:"runtime"`
	Status     Status         `json:"status"`
	Output     string         `json:"output,omitempty"`
	Error      *RunError      `json:"error,omitempty"`
	Steps      []Step         `json:"steps,omitempty"`
	Usage      Usage          `json:"usage"`
	Checkpoint string         `json:"checkpoint_id,omitempty"`
	ApprovalID string         `json:"approval_id,omitempty"`
	StartedAt  time.Time      `json:"started_at"`
	EndedAt    time.Time      `json:"ended_at"`
	Metadata   map[string]any `json:"metadata,omitempty"`
}

func (r RunResult) Duration() time.Duration {
	if r.StartedAt.IsZero() || r.EndedAt.IsZero() {
		return 0
	}
	return r.EndedAt.Sub(r.StartedAt)
}

// Runtime is the single execution contract implemented by both engines.
type Runtime interface {
	Name() string
	Run(ctx context.Context, input RunInput) (RunResult, error)
}

// ErrNoRuntime indicates an explicit runtime selection could not be resolved.
var ErrNoRuntime = errors.New("agent runtime unavailable")

// Registry resolves explicit per-agent/workflow selections with a
// backward-compatible native default.
type Registry struct {
	runtimes       map[string]Runtime
	defaultRuntime string
}

func NewRegistry(defaultRuntime string) *Registry {
	if defaultRuntime != RuntimeADK {
		defaultRuntime = RuntimeNative
	}
	return &Registry{runtimes: map[string]Runtime{}, defaultRuntime: defaultRuntime}
}

func (r *Registry) Register(rt Runtime) error {
	if rt == nil || strings.TrimSpace(rt.Name()) == "" {
		return errors.New("invalid runtime")
	}
	r.runtimes[rt.Name()] = rt
	return nil
}

// Resolve always honors an explicit selection. Only an empty selection falls
// back to the registry default; an unknown explicit runtime is an error.
func (r *Registry) Resolve(explicit string) (Runtime, error) {
	name := strings.TrimSpace(explicit)
	if name == "" {
		name = r.defaultRuntime
	}
	rt, ok := r.runtimes[name]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrNoRuntime, name)
	}
	return rt, nil
}
