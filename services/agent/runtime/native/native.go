// Package native adapts ChiChi's existing agent runtime to the shared
// execution contract without changing legacy behavior.
package native

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	agentruntime "app/services/agent/runtime"
)

// Executor is the existing agent invocation boundary. Returning output,
// token usage and trace steps keeps this adapter thin and testable.
type Executor func(ctx context.Context, input agentruntime.RunInput) (string, agentruntime.Usage, []agentruntime.Step, error)

type Native struct {
	executor Executor
}

func New(executor Executor) *Native { return &Native{executor: executor} }

func (n *Native) Name() string { return agentruntime.RuntimeNative }

func (n *Native) Run(ctx context.Context, input agentruntime.RunInput) (agentruntime.RunResult, error) {
	result := agentruntime.RunResult{Runtime: agentruntime.RuntimeNative, Status: agentruntime.StatusFailed, StartedAt: time.Now().UTC()}
	if input.RunID == "" {
		input.RunID = newID()
	}
	if input.TraceID == "" {
		input.TraceID = newID()
	}
	result.RunID, result.TraceID = input.RunID, input.TraceID
	if err := input.Validate(); err != nil {
		result.Error = &agentruntime.RunError{Class: "validation", Message: err.Error(), Retryable: false}
		result.EndedAt = time.Now().UTC()
		return result, err
	}
	if n == nil || n.executor == nil {
		err := errors.New("native executor not configured")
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
	result.Status = agentruntime.StatusRunning
	output, usage, steps, err := n.executor(runCtx, input)
	result.Usage, result.Steps = usage, append([]agentruntime.Step(nil), steps...)
	if err == nil && input.MaxTokenBudget > 0 && usage.TotalTokens() > input.MaxTokenBudget {
		err = errors.New("runtime token budget exceeded")
	}
	if err != nil {
		result.Output = ""
		result.Status = agentruntime.StatusFailed
		result.Error = classifyError(runCtx, err)
		result.Usage = usage
		// Preserve the underlying error for errors.Is/As while returning a
		// structured result for observers.
		if runCtx.Err() != nil {
			err = runCtx.Err()
		}
		result.EndedAt = time.Now().UTC()
		return result, err
	}
	result.Output = output
	result.Status = agentruntime.StatusCompleted
	result.EndedAt = time.Now().UTC()
	return result, nil
}

func classifyError(ctx context.Context, err error) *agentruntime.RunError {
	class := "execution"
	retryable := false
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded):
		class, retryable = "timeout", true
	case errors.Is(ctx.Err(), context.Canceled) || errors.Is(err, context.Canceled):
		class = "cancelled"
	default:
		msg := strings.ToLower(err.Error())
		if strings.Contains(msg, "budget") || strings.Contains(msg, "limit") {
			class = "limit"
		} else if strings.Contains(msg, "approval") || strings.Contains(msg, "handoff") {
			class = "human_approval"
		} else if strings.Contains(msg, "invalid") || strings.Contains(msg, "validation") {
			class = "validation"
		}
	}
	return &agentruntime.RunError{Class: class, Message: err.Error(), Retryable: retryable}
}

func newID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return hex.EncodeToString([]byte(time.Now().UTC().Format(time.RFC3339Nano)))
	}
	return hex.EncodeToString(b)
}
