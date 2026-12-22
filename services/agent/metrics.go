package agent

import (
	"context"
	"math"
	"time"

	"app/services/agent/providers"
	"go.laravel.com/db"
)

// recordAttemptUsage writes one row per model-provider attempt so the
// business-facing usage, analytics and finance reports reflect ADK executions
// as well as standalone model operations. Failed attempts are recorded with a
// non-200 status for error-rate visibility. Provider-reported cost is stored
// only when the provider actually reported it; estimated route cost remains in
// the execution trace rather than being presented as a provider invoice.
func recordAttemptUsage(ctx context.Context, attempts []attemptRecord) {
	if len(attempts) == 0 {
		return
	}
	// Usage telemetry is best-effort and must never break an agent turn,
	// including package-level tests that run without an application context.
	defer func() { _ = recover() }()
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	for _, attempt := range attempts {
		status := attempt.Status
		if attempt.Success {
			status = 200
		} else if status == 0 {
			switch attempt.ErrorKind {
			case string(providers.ErrTimeout):
				status = 504
			case string(providers.ErrRateLimited):
				status = 429
			case string(providers.ErrInvalidCredentials):
				status = 401
			case string(providers.ErrPermission):
				status = 403
			case string(providers.ErrInvalidRequest), string(providers.ErrInvalidToolArgs), string(providers.ErrValidation):
				status = 400
			case string(providers.ErrCancelled):
				status = 499
			default:
				status = 503
			}
		}
		provider := attempt.Provider
		if provider == "" {
			provider = "unknown"
		}
		if len(provider) > 20 {
			provider = provider[:20]
		}
		var reported any
		if attempt.Success && attempt.Usage.HasReportedCost {
			micro := attempt.CostMicro
			if micro == 0 && attempt.Usage.ReportedCostUSD > 0 {
				micro = int64(math.Round(attempt.Usage.ReportedCostUSD * 1_000_000))
			}
			reported = micro
		}
		_, _ = db.Exec(writeCtx,
			"insert into chichi_ai_usage (provider,model,http_status,duration_ms,input_tokens,output_tokens,reported_cost_microusd,created_at) values (?,?,?,?,?,?,?,?)",
			provider, attempt.Model, status, attempt.DurationMS, attempt.Usage.InputTokens, attempt.Usage.OutputTokens, reported, time.Now().UTC())
	}
}
