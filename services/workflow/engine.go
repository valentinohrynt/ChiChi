package workflow

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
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
	return s == StatusCompleted || s == StatusFailed || s == StatusCancelled || s == StatusExpired
}

type RunState struct {
	Variables      map[string]any            `json:"variables"`
	NodeState      map[string]string         `json:"node_state"`
	NodeOutputs    map[string]map[string]any `json:"node_outputs"`
	EdgeState      map[string]string         `json:"edge_state"`
	LoopIterations map[string]int            `json:"loop_iterations,omitempty"`
	Steps          int                       `json:"steps"`
}

type Run struct {
	ID              string         `json:"id"`
	Workspace       string         `json:"workspace,omitempty"`
	WorkflowID      string         `json:"workflow_id"`
	WorkflowVersion int            `json:"workflow_version"`
	Status          Status         `json:"status"`
	Input           map[string]any `json:"input"`
	Output          map[string]any `json:"output,omitempty"`
	State           RunState       `json:"state"`
	IdempotencyKey  string         `json:"idempotency_key,omitempty"`
	Error           string         `json:"error,omitempty"`
	WaitingNode     string         `json:"waiting_node,omitempty"`
	ApprovalID      string         `json:"approval_id,omitempty"`
	StartedAt       time.Time      `json:"started_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
	CompletedAt     *time.Time     `json:"completed_at,omitempty"`
	ExpiresAt       *time.Time     `json:"expires_at,omitempty"`
	DryRun          bool           `json:"dry_run,omitempty"`
}

type Event struct {
	ID        int64          `json:"id,omitempty"`
	RunID     string         `json:"run_id"`
	NodeID    string         `json:"node_id,omitempty"`
	Kind      string         `json:"kind"`
	Data      map[string]any `json:"data,omitempty"`
	CreatedAt time.Time      `json:"created_at"`
}

type Approval struct {
	ID        string         `json:"id"`
	RunID     string         `json:"run_id"`
	NodeID    string         `json:"node_id"`
	Status    string         `json:"status"`
	Request   map[string]any `json:"request,omitempty"`
	Decision  string         `json:"decision,omitempty"`
	DecidedBy string         `json:"decided_by,omitempty"`
	ExpiresAt time.Time      `json:"expires_at"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
}

type Checkpoint struct {
	RunID     string         `json:"run_id"`
	Sequence  int            `json:"sequence"`
	NodeID    string         `json:"node_id,omitempty"`
	State     RunState       `json:"state"`
	Status    Status         `json:"status"`
	CreatedAt time.Time      `json:"created_at"`
	Metadata  map[string]any `json:"metadata,omitempty"`
}

// Store persists workflow execution state. Implementations must encrypt
// sensitive payloads and scope queries by run ID.
type Store interface {
	SaveRun(ctx context.Context, run *Run) error
	GetRun(ctx context.Context, id string) (*Run, error)
	FindRunByIdempotency(ctx context.Context, workspace, key string) (*Run, error)
	AppendEvent(ctx context.Context, event Event) error
	ListEvents(ctx context.Context, runID string) ([]Event, error)
	SaveCheckpoint(ctx context.Context, checkpoint Checkpoint) error
	LatestCheckpoint(ctx context.Context, runID string) (Checkpoint, error)
	CreateApproval(ctx context.Context, approval Approval) error
	GetApproval(ctx context.Context, id string) (Approval, error)
	ResolveApproval(ctx context.Context, id, decision, by string, at time.Time) error
}

type HandlerRequest struct {
	Node            Node
	Input           map[string]any
	Variables       map[string]any
	NodeOutputs     map[string]map[string]any
	LoopIteration   int
	LoopMax         int
	RunID           string
	IdempotencyKey  string
	ReadOnly        bool
	Workspace       string
	WorkflowID      string
	WorkflowVersion int
	TraceID         string
	SpanID          string
	Permissions     Permissions
	DryRun          bool
}

type HandlerResult struct {
	Output          map[string]any `json:"output,omitempty"`
	Variables       map[string]any `json:"variables,omitempty"`
	Port            string         `json:"port,omitempty"`
	WaitApproval    bool           `json:"wait_approval,omitempty"`
	ApprovalRequest map[string]any `json:"approval_request,omitempty"`
	Pause           bool           `json:"pause,omitempty"`
	ErrorClass      string         `json:"error_class,omitempty"`
	Metadata        map[string]any `json:"metadata,omitempty"`
}

type Handler func(ctx context.Context, req HandlerRequest) (HandlerResult, error)

type HandlerError struct {
	Class     string
	Message   string
	Retryable bool
	Cause     error
}

func (e *HandlerError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return e.Message
	}
	if e.Cause != nil {
		return e.Cause.Error()
	}
	return e.Class
}
func (e *HandlerError) Unwrap() error { return e.Cause }

type RunOptions struct {
	RunID          string
	IdempotencyKey string
	ExpiresIn      time.Duration
	DryRun         bool
}

type Result struct {
	RunID      string         `json:"run_id"`
	Status     Status         `json:"status"`
	Output     map[string]any `json:"output,omitempty"`
	State      RunState       `json:"state"`
	Error      string         `json:"error,omitempty"`
	ApprovalID string         `json:"approval_id,omitempty"`
	Events     []Event        `json:"events,omitempty"`
}

type Engine struct {
	Registry           *NodeRegistry
	Store              Store
	Handlers           map[string]Handler
	Now                func() time.Time
	Sleep              func(context.Context, time.Duration) error
	Definitions        DefinitionProvider
	DefinitionResolver func(ctx context.Context, id string, version int) (Definition, error)
	Observer           func(ctx context.Context, span Span)
	locks              sync.Map
}

// Span is one execution event emitted to the optional application observer.
// The workflow package stays independent of any telemetry backend.
type Span struct {
	TraceID         string
	SpanID          string
	ParentSpanID    string
	RunID           string
	Workspace       string
	WorkflowID      string
	WorkflowVersion int
	NodeID          string
	Kind            string
	Name            string
	Status          string
	Error           string
	StartedAt       time.Time
	EndedAt         time.Time
	DurationMS      int64
	Attributes      map[string]any
}

func TraceIDForRun(runID string) string { return "wf-" + runID }

func SpanIDFor(runID, part string) string {
	sum := sha256.Sum256([]byte(runID + "\x00" + part))
	return hex.EncodeToString(sum[:16])
}

func (e *Engine) observe(ctx context.Context, span Span) {
	if e.Observer != nil {
		e.Observer(ctx, span)
	}
}

func NewEngine(registry *NodeRegistry, store Store) *Engine {
	e := &Engine{Registry: registry, Store: store, Handlers: map[string]Handler{}, Now: func() time.Time { return time.Now().UTC() }, Sleep: defaultSleep}
	e.registerBuiltinHandlers()
	return e
}

func (e *Engine) RegisterHandler(nodeType string, handler Handler) {
	e.Handlers[nodeType] = handler
}

func defaultSleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (e *Engine) lock(id string) func() {
	value, _ := e.locks.LoadOrStore(id, &sync.Mutex{})
	mu := value.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

func (e *Engine) now() time.Time {
	if e.Now != nil {
		return e.Now().UTC()
	}
	return time.Now().UTC()
}

func newRunID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return hex.EncodeToString([]byte(fmt.Sprintf("%d", time.Now().UnixNano())))
	}
	return hex.EncodeToString(b)
}

func cloneMap(source map[string]any) map[string]any {
	out := make(map[string]any, len(source))
	for k, v := range source {
		out[k] = v
	}
	return out
}

// Run validates and executes a workflow, persisting checkpoints after each
// node and stopping durably at approval/pause boundaries.
func (e *Engine) Run(ctx context.Context, def Definition, input map[string]any, opts RunOptions) (Result, error) {
	if e == nil || e.Store == nil || e.Registry == nil {
		return Result{}, errors.New("workflow engine is not configured")
	}
	c, err := Compile(def, e.Registry)
	if err != nil {
		return Result{}, err
	}
	runID := strings.TrimSpace(opts.RunID)
	if runID == "" {
		runID = newRunID()
	}
	if len(runID) > 128 {
		return Result{}, errors.New("invalid run ID")
	}
	unlock := e.lock(runID)
	defer unlock()
	workspace := def.Workspace
	if opts.IdempotencyKey != "" {
		if existing, err := e.Store.FindRunByIdempotency(ctx, workspace, opts.IdempotencyKey); err == nil && existing != nil {
			return e.resultFromRun(ctx, existing)
		}
	}
	now := e.now()
	run := &Run{
		ID: runID, Workspace: workspace, WorkflowID: def.ID, WorkflowVersion: def.Version,
		Status: StatusRunning, Input: cloneMap(input), IdempotencyKey: opts.IdempotencyKey,
		StartedAt: now, UpdatedAt: now, DryRun: opts.DryRun,
		State: RunState{
			Variables: cloneMap(input), NodeState: map[string]string{}, NodeOutputs: map[string]map[string]any{},
			EdgeState: map[string]string{}, LoopIterations: map[string]int{},
		},
	}
	if def.Version == 0 {
		run.WorkflowVersion = 1
	}
	if opts.ExpiresIn > 0 {
		if opts.ExpiresIn < time.Minute || opts.ExpiresIn > 30*24*time.Hour {
			return Result{}, errors.New("invalid run expiry")
		}
		expires := now.Add(opts.ExpiresIn)
		run.ExpiresAt = &expires
	}
	for _, node := range def.Nodes {
		state := "pending"
		if node.Disabled {
			state = "skipped"
		}
		run.State.NodeState[node.ID] = state
	}
	for _, edge := range def.Edges {
		run.State.EdgeState[edgeID(edge)] = "pending"
	}
	if err := e.Store.SaveRun(ctx, run); err != nil {
		return Result{}, err
	}
	if err := e.appendEvent(ctx, run, "", "run_started", map[string]any{"workflow_id": def.ID, "workflow_version": run.WorkflowVersion}); err != nil {
		return Result{}, err
	}
	return e.drive(ctx, run, c)
}

// Resume continues an approval, paused, or interrupted run. Empty decision
// simply continues a paused run. Expired approvals cannot be resumed.
func (e *Engine) Resume(ctx context.Context, runID, decision, by string) (Result, error) {
	if e == nil || e.Store == nil || e.Registry == nil {
		return Result{}, errors.New("workflow engine is not configured")
	}
	unlock := e.lock(runID)
	defer unlock()
	run, err := e.Store.GetRun(ctx, runID)
	if err != nil {
		return Result{}, err
	}
	now := e.now()
	if run.ExpiresAt != nil && now.After(*run.ExpiresAt) {
		run.Status = StatusExpired
		run.Error = "workflow run expired"
		run.UpdatedAt = now
		_ = e.Store.SaveRun(ctx, run)
		return e.resultFromRun(ctx, run)
	}
	if run.Status.Terminal() {
		return e.resultFromRun(ctx, run)
	}
	// Recompile the exact persisted version through a supplied definition.
	def, err := e.definitionForRun(ctx, run)
	if err != nil {
		return Result{}, err
	}
	c, err := Compile(def, e.Registry)
	if err != nil {
		return Result{}, err
	}
	if run.Status == StatusWaitingApproval {
		if decision != "approved" && decision != "rejected" {
			return Result{}, errors.New("approval decision must be approved or rejected")
		}
		if strings.TrimSpace(by) == "" || len(by) > 64 {
			return Result{}, errors.New("approval actor required")
		}
		approval, err := e.Store.GetApproval(ctx, run.ApprovalID)
		if err != nil {
			return Result{}, err
		}
		if approval.Status != "pending" {
			return Result{}, errors.New("approval already resolved")
		}
		if now.After(approval.ExpiresAt) {
			run.Status, run.Error, run.UpdatedAt = StatusExpired, "approval expired", now
			_ = e.Store.SaveRun(ctx, run)
			return e.resultFromRun(ctx, run)
		}
		if err := e.Store.ResolveApproval(ctx, approval.ID, decision, by, now); err != nil {
			return Result{}, err
		}
		nodeID := run.WaitingNode
		if nodeID == "" {
			nodeID = approval.NodeID
		}
		e.observe(ctx, Span{
			TraceID: TraceIDForRun(run.ID), SpanID: SpanIDFor(run.ID, "approval:"+approval.ID),
			ParentSpanID: SpanIDFor(run.ID, "workflow"), RunID: run.ID, Workspace: run.Workspace,
			WorkflowID: run.WorkflowID, WorkflowVersion: run.WorkflowVersion, NodeID: nodeID,
			Kind: "human_approval", Name: "approval_resolved", Status: "completed",
			StartedAt: approval.CreatedAt, EndedAt: now, DurationMS: now.Sub(approval.CreatedAt).Milliseconds(),
			Attributes: map[string]any{"approval_id": approval.ID, "decision": decision, "by": by},
		})
		run.State.NodeState[nodeID] = "completed"
		run.State.NodeOutputs[nodeID] = map[string]any{"approved": decision == "approved", "decided_by": by, "decision": decision}
		run.WaitingNode, run.ApprovalID, run.Error = "", "", ""
		port := decision
		if node, ok := c.byID[nodeID]; ok && node.Type == "customer_confirmation" {
			if decision == "approved" {
				port = "confirmed"
			} else {
				port = "declined"
			}
		}
		if err := e.settleEdges(ctx, run, c, nodeID, port); err != nil {
			return Result{}, err
		}
		if err := e.appendEvent(ctx, run, nodeID, "approval_resolved", map[string]any{"decision": decision, "by": by}); err != nil {
			return Result{}, err
		}
		run.Status = StatusRunning
		if err := e.Store.SaveRun(ctx, run); err != nil {
			return Result{}, err
		}
		return e.drive(ctx, run, c)
	}
	// No node should remain running in a persisted checkpoint; a crash during
	// a side-effecting node is reconciled instead of replayed.
	for id, state := range run.State.NodeState {
		if state == "running" {
			run.State.NodeState[id] = "failed"
			run.Status, run.Error = StatusFailed, "interrupted while node was running; reconcile side effects before retrying"
			run.UpdatedAt = now
			_ = e.Store.SaveRun(ctx, run)
			return e.resultFromRun(ctx, run)
		}
	}
	run.Status = StatusRunning
	run.UpdatedAt = now
	resumedAt := e.now()
	e.observe(ctx, Span{
		TraceID: TraceIDForRun(run.ID), SpanID: SpanIDFor(run.ID, fmt.Sprintf("resume:%d", run.State.Steps)),
		ParentSpanID: SpanIDFor(run.ID, "workflow"), RunID: run.ID, Workspace: run.Workspace,
		WorkflowID: run.WorkflowID, WorkflowVersion: run.WorkflowVersion, Kind: "resume",
		Name: "workflow_resume", Status: "running", StartedAt: resumedAt, EndedAt: resumedAt,
		Attributes: map[string]any{"steps": run.State.Steps},
	})
	if err := e.Store.SaveRun(ctx, run); err != nil {
		return Result{}, err
	}
	return e.drive(ctx, run, c)
}

// definitionForRun loads the exact version for persistent stores. Engines
// using the in-memory store can set Definitions.
func (e *Engine) definitionForRun(ctx context.Context, run *Run) (Definition, error) {
	if e.Definitions != nil {
		return e.Definitions.GetDefinition(ctx, run.WorkflowID, run.WorkflowVersion)
	}
	if e.DefinitionResolver != nil {
		return e.DefinitionResolver(ctx, run.WorkflowID, run.WorkflowVersion)
	}
	return Definition{}, errors.New("workflow definition resolver not configured")
}

// Definitions and DefinitionResolver support durable Resume without coupling
// the execution engine to a specific version store.
type DefinitionProvider interface {
	GetDefinition(ctx context.Context, id string, version int) (Definition, error)
}

func (e *Engine) Pause(ctx context.Context, runID string) error {
	unlock := e.lock(runID)
	defer unlock()
	run, err := e.Store.GetRun(ctx, runID)
	if err != nil {
		return err
	}
	if run.Status.Terminal() || run.Status == StatusPaused {
		return nil
	}
	run.Status, run.UpdatedAt = StatusPaused, e.now()
	if err := e.Store.SaveRun(ctx, run); err != nil {
		return err
	}
	return e.appendEvent(ctx, run, "", "run_paused", nil)
}

func (e *Engine) Cancel(ctx context.Context, runID string) error {
	unlock := e.lock(runID)
	defer unlock()
	run, err := e.Store.GetRun(ctx, runID)
	if err != nil {
		return err
	}
	if run.Status.Terminal() {
		return nil
	}
	now := e.now()
	run.Status, run.Error, run.UpdatedAt, run.CompletedAt = StatusCancelled, "workflow cancelled", now, &now
	if err := e.Store.SaveRun(ctx, run); err != nil {
		return err
	}
	return e.appendEvent(ctx, run, "", "run_cancelled", nil)
}

func (e *Engine) drive(ctx context.Context, run *Run, c *compiled) (Result, error) {
	limit := c.limits
	runCtx, cancel := context.WithTimeout(ctx, time.Duration(limit.MaxDurationMS)*time.Millisecond)
	defer cancel()
	for {
		if err := runCtx.Err(); err != nil {
			run.Status, run.Error = StatusFailed, "workflow duration limit exceeded"
			if errors.Is(ctx.Err(), context.Canceled) {
				run.Status, run.Error = StatusCancelled, "workflow cancelled"
			}
			return e.finish(ctx, run, nil)
		}
		if err := e.propagateSkipped(ctx, run, c); err != nil {
			return Result{}, err
		}
		ready := e.readyNodes(run, c)
		if len(ready) == 0 {
			if e.allSettled(run, c) {
				run.Status = StatusCompleted
				if err := e.finalizeOutput(run, c); err != nil {
					return Result{}, err
				}
			} else {
				run.Status, run.Error = StatusFailed, "workflow stalled with no runnable node (possible rejected approval branch)"
			}
			return e.finish(ctx, run, nil)
		}
		if run.State.Steps+len(ready) > limit.MaxSteps {
			run.Status, run.Error = StatusFailed, "workflow step limit exceeded"
			return e.finish(ctx, run, nil)
		}
		// Wait-capable nodes are handled one at a time before parallel work so
		// a pause never races with unrelated side effects.
		waitIndex := -1
		for i, node := range ready {
			if node.Type == "human_approval" || node.Type == "manual_input" {
				waitIndex = i
				break
			}
		}
		batch := ready
		if waitIndex >= 0 {
			batch = []Node{ready[waitIndex]}
		} else if len(batch) > limit.MaxParallel {
			batch = batch[:limit.MaxParallel]
		}
		results := e.executeBatch(runCtx, run, c, batch)
		for _, item := range results {
			run.State.Steps++
			node := item.node
			res, err := item.result, item.err
			run.State.NodeOutputs[node.ID] = res.Output
			if res.Output == nil {
				run.State.NodeOutputs[node.ID] = map[string]any{}
			}
			for k, v := range res.Variables {
				if _, protected := run.Input[k]; protected && strings.HasPrefix(k, "_") {
					continue
				}
				run.State.Variables[k] = v
			}
			eventData := map[string]any{"input": sanitizeValue(upstreamInput(run, c, node)), "output": sanitizeValue(res.Output), "metadata": sanitizeValue(res.Metadata)}
			if err != nil {
				run.State.NodeState[node.ID] = "failed"
				class := "execution"
				var he *HandlerError
				if errors.As(err, &he) && he.Class != "" {
					class = he.Class
				}
				run.Status, run.Error = StatusFailed, fmt.Sprintf("node %s failed (%s): %v", node.ID, class, err)
				run.UpdatedAt = e.now()
				_ = e.appendEvent(ctx, run, node.ID, "node_failed", map[string]any{"error": run.Error, "class": class})
				return e.finish(ctx, run, nil)
			}
			if res.WaitApproval {
				approvalID := newRunID()
				expires := e.now().Add(24 * time.Hour)
				if sec, ok := numberAsFloat(node.Config["expires_in_seconds"]); ok && sec >= 1 && sec <= 604800 {
					expires = e.now().Add(time.Duration(sec) * time.Second)
				}
				run.State.NodeState[node.ID] = "waiting"
				run.WaitingNode, run.ApprovalID, run.Status = node.ID, approvalID, StatusWaitingApproval
				run.UpdatedAt = e.now()
				request := res.ApprovalRequest
				if request == nil {
					request = map[string]any{"node": node.ID, "prompt": node.Config["prompt"]}
				}
				if err := e.Store.CreateApproval(ctx, Approval{ID: approvalID, RunID: run.ID, NodeID: node.ID, Status: "pending", Request: sanitizeValue(request).(map[string]any), ExpiresAt: expires, CreatedAt: e.now(), UpdatedAt: e.now()}); err != nil {
					return Result{}, err
				}
				if err := e.appendEvent(ctx, run, node.ID, "approval_requested", map[string]any{"approval_id": approvalID, "expires_at": expires}); err != nil {
					return Result{}, err
				}
				if err := e.checkpoint(ctx, run, node.ID); err != nil {
					return Result{}, err
				}
				if err := e.Store.SaveRun(ctx, run); err != nil {
					return Result{}, err
				}
				e.observeRun(ctx, run, c)
				return e.resultFromRun(ctx, run)
			}
			if res.Pause {
				run.State.NodeState[node.ID] = "completed"
				run.Status = StatusPaused
				run.UpdatedAt = e.now()
				if err := e.settleEdges(ctx, run, c, node.ID, res.Port); err != nil {
					return Result{}, err
				}
				_ = e.appendEvent(ctx, run, node.ID, "node_paused", eventData)
				if err := e.checkpoint(ctx, run, node.ID); err != nil {
					return Result{}, err
				}
				if err := e.Store.SaveRun(ctx, run); err != nil {
					return Result{}, err
				}
				e.observeRun(ctx, run, c)
				return e.resultFromRun(ctx, run)
			}
			if err := e.completeNode(ctx, run, c, node, res, eventData); err != nil {
				return Result{}, err
			}
		}
		if err := e.Store.SaveRun(ctx, run); err != nil {
			return Result{}, err
		}
	}
}

type batchItem struct {
	node   Node
	result HandlerResult
	err    error
}

func (e *Engine) executeBatch(ctx context.Context, run *Run, c *compiled, nodes []Node) []batchItem {
	items := make([]batchItem, len(nodes))
	var wg sync.WaitGroup
	for i := range nodes {
		items[i].node = nodes[i]
		wg.Add(1)
		go func(index int, node Node) {
			defer wg.Done()
			items[index].result, items[index].err = e.executeNode(ctx, run, c, node)
		}(i, nodes[i])
	}
	wg.Wait()
	sort.SliceStable(items, func(i, j int) bool { return c.order[items[i].node.ID] < c.order[items[j].node.ID] })
	return items
}

func (e *Engine) executeNode(ctx context.Context, run *Run, c *compiled, node Node) (HandlerResult, error) {
	handler := e.Handlers[node.Type]
	if handler == nil {
		return HandlerResult{}, &HandlerError{Class: "unsupported_node", Message: "no handler registered for node type " + node.Type}
	}
	started := e.now()
	rootSpanID := SpanIDFor(run.ID, "workflow")
	nodeSpanID := SpanIDFor(run.ID, fmt.Sprintf("node:%s:%d", node.ID, run.State.LoopIterations[node.ID]))
	req := HandlerRequest{
		Node: node, Input: upstreamInput(run, c, node), Variables: cloneMap(run.State.Variables),
		NodeOutputs: cloneNodeOutputs(run.State.NodeOutputs), LoopIteration: run.State.LoopIterations[node.ID],
		RunID: run.ID, IdempotencyKey: run.ID + ":" + node.ID + ":" + fmt.Sprint(run.State.LoopIterations[node.ID]),
		Workspace: run.Workspace, WorkflowID: run.WorkflowID, WorkflowVersion: run.WorkflowVersion,
		TraceID: TraceIDForRun(run.ID), SpanID: nodeSpanID, Permissions: c.def.Permissions,
		DryRun: run.DryRun,
	}
	if max, ok := numberAsFloat(node.Config["max_iterations"]); ok {
		req.LoopMax = int(max)
	}
	if readOnly, ok := node.Config["read_only"].(bool); ok {
		req.ReadOnly = readOnly
	}
	maxRetries := c.def.RetryPolicy.MaxRetries
	if n, ok := numberAsFloat(node.Config["max_retries"]); ok && int(n) >= 0 && int(n) <= 5 {
		maxRetries = int(n)
	}
	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		res, err := handler(ctx, req)
		if err == nil {
			if res.Metadata == nil {
				res.Metadata = map[string]any{}
			}
			res.Metadata["attempts"] = attempt + 1
			status, kind, name := "completed", "node", node.Type
			if spec, ok := c.registry.Spec(node.Type); ok {
				if spec.Category == CategoryRetrieval {
					kind = "retrieval"
				}
				if spec.Category == CategoryCommunication {
					kind = "gateway"
				}
			}
			attributes := map[string]any{
				"node_id": node.ID, "node_type": node.Type, "attempts": attempt + 1,
				"workspace": run.Workspace, "read_only": req.ReadOnly, "loop_iteration": req.LoopIteration,
			}
			if res.Port != "" {
				attributes["port"] = res.Port
			}
			if res.WaitApproval {
				status, kind, name = "waiting_approval", "human_approval", "approval_requested"
				attributes["approval_requested"] = true
			}
			ended := e.now()
			e.observe(ctx, Span{
				TraceID: req.TraceID, SpanID: req.SpanID, ParentSpanID: rootSpanID, RunID: run.ID,
				Workspace: run.Workspace, WorkflowID: run.WorkflowID, WorkflowVersion: run.WorkflowVersion,
				NodeID: node.ID, Kind: kind, Name: name, Status: status, StartedAt: started, EndedAt: ended,
				DurationMS: ended.Sub(started).Milliseconds(), Attributes: attributes,
			})
			return res, nil
		}
		lastErr = err
		retryable := false
		var he *HandlerError
		if errors.As(err, &he) {
			retryable = he.Retryable
		}
		if !retryable || attempt >= maxRetries || ctx.Err() != nil {
			break
		}
		e.observe(ctx, Span{
			TraceID: req.TraceID, SpanID: SpanIDFor(run.ID, fmt.Sprintf("retry:%s:%d:%d", node.ID, req.LoopIteration, attempt)),
			ParentSpanID: req.SpanID, RunID: run.ID, Workspace: run.Workspace, WorkflowID: run.WorkflowID,
			WorkflowVersion: run.WorkflowVersion, NodeID: node.ID, Kind: "retry", Name: "node_retry",
			Status: "failed", StartedAt: e.now(), EndedAt: e.now(), Attributes: map[string]any{"attempt": attempt + 1, "next_attempt": attempt + 2},
		})
		if len(c.def.RetryPolicy.RetryErrors) > 0 {
			class := ""
			if errors.As(err, &he) {
				class = he.Class
			}
			allowed := false
			for _, name := range c.def.RetryPolicy.RetryErrors {
				if name == class {
					allowed = true
					break
				}
			}
			if !allowed {
				break
			}
		}
		backoff := c.def.RetryPolicy.BackoffMS
		if backoff <= 0 {
			backoff = 100
		}
		delay := time.Duration(backoff*(attempt+1)) * time.Millisecond
		if delay > 30*time.Second {
			delay = 30 * time.Second
		}
		if e.Sleep != nil {
			if err := e.Sleep(ctx, delay); err != nil {
				break
			}
		}
	}
	errorText := ""
	if lastErr != nil {
		errorText = lastErr.Error()
		if len(errorText) > 1000 {
			errorText = errorText[:1000]
		}
	}
	ended := e.now()
	e.observe(ctx, Span{
		TraceID: req.TraceID, SpanID: req.SpanID, ParentSpanID: rootSpanID, RunID: run.ID,
		Workspace: run.Workspace, WorkflowID: run.WorkflowID, WorkflowVersion: run.WorkflowVersion,
		NodeID: node.ID, Kind: "node", Name: node.Type, Status: "failed", Error: errorText,
		StartedAt: started, EndedAt: ended, DurationMS: ended.Sub(started).Milliseconds(),
		Attributes: map[string]any{"node_id": node.ID, "node_type": node.Type, "attempts": maxRetries + 1},
	})
	return HandlerResult{}, lastErr
}

func (e *Engine) completeNode(ctx context.Context, run *Run, c *compiled, node Node, res HandlerResult, eventData map[string]any) error {
	if node.Type == "condition" && res.Port != "true" && res.Port != "false" {
		return errors.New("condition handler must select true or false port")
	}
	if node.Type == "loop" {
		if res.Port != "body" && res.Port != "done" {
			return errors.New("loop handler must select body or done port")
		}
		if res.Port == "body" {
			run.State.NodeState[node.ID] = "awaiting_return"
			if err := e.settleEdges(ctx, run, c, node.ID, "body"); err != nil {
				return err
			}
			// The done edge is skipped for this iteration and reset when the
			// loop returns from its body.
			for _, edge := range c.out[node.ID] {
				if edge.FromPort == "done" {
					run.State.EdgeState[edgeID(edge)] = "skipped"
				}
			}
		} else {
			run.State.NodeState[node.ID] = "completed"
			if err := e.settleEdges(ctx, run, c, node.ID, "done"); err != nil {
				return err
			}
		}
		eventData["port"] = res.Port
		eventData["loop_iteration"] = run.State.LoopIterations[node.ID]
		if err := e.appendEvent(ctx, run, node.ID, "node_completed", eventData); err != nil {
			return err
		}
		return e.checkpoint(ctx, run, node.ID)
	}
	run.State.NodeState[node.ID] = "completed"
	port := res.Port
	if port == "" {
		port = "out"
	}
	if err := e.settleEdges(ctx, run, c, node.ID, port); err != nil {
		return err
	}
	eventData["port"] = port
	if err := e.appendEvent(ctx, run, node.ID, "node_completed", eventData); err != nil {
		return err
	}
	if err := e.checkpoint(ctx, run, node.ID); err != nil {
		return err
	}
	return e.Store.SaveRun(ctx, run)
}

func (e *Engine) settleEdges(ctx context.Context, run *Run, c *compiled, nodeID, port string) error {
	node := c.byID[nodeID]
	for _, edge := range c.out[nodeID] {
		id := edgeID(edge)
		target := c.byID[edge.To]
		if edge.FromPort == port {
			if target.Disabled {
				run.State.EdgeState[id] = "skipped"
				continue
			}
			// A loop cycle back-edge enters an awaiting loop controller.
			if loopSet, isLoop := c.loopCycles[edge.To]; isLoop && loopSet[edge.From] && run.State.NodeState[edge.To] == "awaiting_return" {
				if err := e.handleLoopReturn(run, c, edge.To, edge); err != nil {
					return err
				}
				continue
			}
			run.State.EdgeState[id] = "activated"
		} else {
			run.State.EdgeState[id] = "skipped"
		}
	}
	_ = node
	return nil
}

func (e *Engine) handleLoopReturn(run *Run, c *compiled, loopID string, back Edge) error {
	cycle := c.loopCycles[loopID]
	run.State.EdgeState[edgeID(back)] = "skipped"
	iterations := run.State.LoopIterations[loopID] + 1
	node := c.byID[loopID]
	maxIterations := c.limits.MaxLoopIterations
	if n, ok := numberAsFloat(node.Config["max_iterations"]); ok && int(n) < maxIterations && int(n) > 0 {
		maxIterations = int(n)
	}
	if iterations > maxIterations {
		run.State.NodeState[loopID] = "completed"
		if err := e.settleEdges(nil, run, c, loopID, "done"); err != nil {
			return err
		}
		return nil
	}
	run.State.LoopIterations[loopID] = iterations
	// Reset the cycle body so the next iteration executes cleanly. Edges from
	// outside the cycle into the loop remain settled.
	for id := range cycle {
		if id == loopID {
			continue
		}
		if c.byID[id].Disabled {
			run.State.NodeState[id] = "skipped"
		} else {
			run.State.NodeState[id] = "pending"
		}
		delete(run.State.NodeOutputs, id)
		for _, edge := range c.out[id] {
			run.State.EdgeState[edgeID(edge)] = "pending"
		}
	}
	for _, edge := range c.out[loopID] {
		run.State.EdgeState[edgeID(edge)] = "pending"
	}
	run.State.NodeState[loopID] = "pending"
	return nil
}

func (e *Engine) propagateSkipped(ctx context.Context, run *Run, c *compiled) error {
	changed := true
	for changed {
		changed = false
		for _, node := range c.def.Nodes {
			if run.State.NodeState[node.ID] != "pending" || node.ID == c.triggerID {
				continue
			}
			edges := c.in[node.ID]
			settled, activated := true, false
			for _, edge := range edges {
				if c.cycleIn[node.ID] != nil && c.cycleIn[node.ID][edge.From+"|"+edge.To] {
					continue
				}
				state := run.State.EdgeState[edgeID(edge)]
				if state == "pending" {
					settled = false
				}
				if state == "activated" {
					activated = true
				}
			}
			if settled && !activated {
				run.State.NodeState[node.ID] = "skipped"
				changed = true
				for _, edge := range c.out[node.ID] {
					run.State.EdgeState[edgeID(edge)] = "skipped"
				}
				_ = e.appendEvent(ctx, run, node.ID, "node_skipped", nil)
			}
		}
	}
	return nil
}

func (e *Engine) readyNodes(run *Run, c *compiled) []Node {
	ready := []Node{}
	for _, node := range c.def.Nodes {
		if node.Disabled || run.State.NodeState[node.ID] != "pending" {
			continue
		}
		if node.ID == c.triggerID {
			ready = append(ready, node)
			continue
		}
		settled, activated := true, false
		for _, edge := range c.in[node.ID] {
			if c.cycleIn[node.ID] != nil && c.cycleIn[node.ID][edge.From+"|"+edge.To] {
				continue
			}
			state := run.State.EdgeState[edgeID(edge)]
			if state == "pending" {
				settled = false
				break
			}
			if state == "activated" {
				activated = true
			}
		}
		if settled && activated {
			ready = append(ready, node)
		}
	}
	return ready
}

func (e *Engine) allSettled(run *Run, c *compiled) bool {
	for _, node := range c.def.Nodes {
		state := run.State.NodeState[node.ID]
		if state != "completed" && state != "skipped" {
			return false
		}
	}
	return true
}

func (e *Engine) finalizeOutput(run *Run, c *compiled) error {
	terminal := map[string]any{}
	for _, node := range c.def.Nodes {
		if run.State.NodeState[node.ID] != "completed" {
			continue
		}
		if node.Type == "end" || len(c.out[node.ID]) == 0 {
			terminal[node.ID] = run.State.NodeOutputs[node.ID]
		}
	}
	run.Output = map[string]any{"variables": run.State.Variables, "nodes": run.State.NodeOutputs, "terminal": terminal}
	return nil
}

func (e *Engine) finish(ctx context.Context, run *Run, c *compiled) (Result, error) {
	now := e.now()
	run.UpdatedAt = now
	run.CompletedAt = &now
	if err := e.checkpoint(ctx, run, ""); err != nil {
		return Result{}, err
	}
	if err := e.Store.SaveRun(ctx, run); err != nil {
		return Result{}, err
	}
	_ = e.appendEvent(ctx, run, "", "run_"+string(run.Status), map[string]any{"error": run.Error})
	e.observeRun(ctx, run, c)
	return e.resultFromRun(ctx, run)
}

func (e *Engine) observeRun(ctx context.Context, run *Run, c *compiled) {
	if e.Observer == nil || run == nil {
		return
	}
	ended := e.now()
	name := run.WorkflowID
	if c != nil && c.def.Name != "" {
		name = c.def.Name
	}
	started := run.StartedAt
	if started.IsZero() {
		started = ended
	}
	e.observe(ctx, Span{
		TraceID: TraceIDForRun(run.ID), SpanID: SpanIDFor(run.ID, "workflow"), RunID: run.ID,
		Workspace: run.Workspace, WorkflowID: run.WorkflowID, WorkflowVersion: run.WorkflowVersion,
		Kind: "workflow", Name: name, Status: string(run.Status), Error: run.Error,
		StartedAt: started, EndedAt: ended, DurationMS: ended.Sub(started).Milliseconds(),
		Attributes: map[string]any{"steps": run.State.Steps, "workflow_id": run.WorkflowID, "workflow_version": run.WorkflowVersion},
	})
}

func (e *Engine) checkpoint(ctx context.Context, run *Run, nodeID string) error {
	latest, err := e.Store.LatestCheckpoint(ctx, run.ID)
	seq := 0
	if err == nil {
		seq = latest.Sequence + 1
	}
	now := e.now()
	if err := e.Store.SaveCheckpoint(ctx, Checkpoint{RunID: run.ID, Sequence: seq, NodeID: nodeID, State: run.State, Status: run.Status, CreatedAt: now}); err != nil {
		return err
	}
	e.observe(ctx, Span{
		TraceID: TraceIDForRun(run.ID), SpanID: SpanIDFor(run.ID, fmt.Sprintf("checkpoint:%d", seq)),
		ParentSpanID: SpanIDFor(run.ID, "workflow"), RunID: run.ID, Workspace: run.Workspace,
		WorkflowID: run.WorkflowID, WorkflowVersion: run.WorkflowVersion, NodeID: nodeID,
		Kind: "checkpoint", Name: "checkpoint", Status: string(run.Status), StartedAt: now, EndedAt: now,
		Attributes: map[string]any{"sequence": seq, "node_id": nodeID},
	})
	return nil
}

func (e *Engine) appendEvent(ctx context.Context, run *Run, nodeID, kind string, data map[string]any) error {
	return e.Store.AppendEvent(ctx, Event{RunID: run.ID, NodeID: nodeID, Kind: kind, Data: data, CreatedAt: e.now()})
}

func (e *Engine) resultFromRun(ctx context.Context, run *Run) (Result, error) {
	events, _ := e.Store.ListEvents(ctx, run.ID)
	return Result{RunID: run.ID, Status: run.Status, Output: run.Output, State: run.State, Error: run.Error, ApprovalID: run.ApprovalID, Events: events}, nil
}

func upstreamInput(run *Run, c *compiled, node Node) map[string]any {
	out := map[string]any{}
	for _, edge := range c.in[node.ID] {
		if run.State.EdgeState[edgeID(edge)] == "activated" {
			if value, ok := run.State.NodeOutputs[edge.From]; ok {
				out[edge.From] = value
			}
		}
	}
	return out
}

func cloneNodeOutputs(source map[string]map[string]any) map[string]map[string]any {
	out := make(map[string]map[string]any, len(source))
	for k, v := range source {
		out[k] = cloneMap(v)
	}
	return out
}

func sanitizeValue(value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, item := range v {
			if secretKeyPattern.MatchString(k) {
				out[k] = "[redacted]"
			} else {
				out[k] = sanitizeValue(item)
			}
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = sanitizeValue(item)
		}
		return out
	default:
		return value
	}
}
