package providers

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"app/services/acceptancebudget"
)

var ErrBudgetExceeded = errors.New("model routing cost budget exceeded")

// ProviderLookup resolves a configured provider by ID.
type ProviderLookup interface {
	Resolve(id string) (Provider, error)
}

// Route describes primary and fallback models. Configuration is ordered and
// deterministic: fallbacks are attempted in slice order.
type Route struct {
	ID                   string       `json:"id"`
	Workspace            string       `json:"workspace,omitempty"`
	Primary              string       `json:"primary"`
	Fallbacks            []string     `json:"fallbacks,omitempty"`
	MaxAttempts          int          `json:"max_attempts,omitempty"`
	TotalTimeoutMS       int          `json:"total_timeout_ms,omitempty"`
	MaxCostMicroUSD      int64        `json:"max_cost_microusd,omitempty"`
	InputCostPerMillion  float64      `json:"input_cost_per_million,omitempty"`
	OutputCostPerMillion float64      `json:"output_cost_per_million,omitempty"`
	RequiredCapabilities []Capability `json:"required_capabilities,omitempty"`
	Revision             string       `json:"revision,omitempty"`
}

func (r Route) Validate() error {
	if len(r.ID) > 64 || strings.TrimSpace(r.Primary) == "" || len(r.Fallbacks) > 8 || r.MaxAttempts < 0 || r.MaxAttempts > 16 || r.TotalTimeoutMS < 0 || r.TotalTimeoutMS > 300000 {
		return errors.New("invalid model route")
	}
	if r.TotalTimeoutMS > 0 && r.TotalTimeoutMS < 100 {
		return errors.New("route timeout too short")
	}
	if r.MaxCostMicroUSD < 0 || r.InputCostPerMillion < 0 || r.OutputCostPerMillion < 0 {
		return errors.New("invalid route budget")
	}
	seen := map[string]bool{r.Primary: true}
	for _, id := range r.Fallbacks {
		if strings.TrimSpace(id) == "" || seen[id] {
			return errors.New("duplicate or empty fallback provider")
		}
		seen[id] = true
	}
	for _, cap := range r.RequiredCapabilities {
		if !validCapability(cap) {
			return errors.New("invalid required capability")
		}
	}
	return nil
}

func validCapability(c Capability) bool {
	switch c {
	case CapabilityChat, CapabilityStructuredOutput, CapabilityToolCalling, CapabilityStreaming,
		CapabilityImageInput, CapabilityAudioInput, CapabilityEmbeddings:
		return true
	default:
		return false
	}
}

// Attempt is one provider call in the route trace.
type Attempt struct {
	ProviderID string    `json:"provider_id"`
	Provider   string    `json:"provider"`
	Model      string    `json:"model"`
	Success    bool      `json:"success"`
	ErrorKind  ErrorKind `json:"error_kind,omitempty"`
	Status     int       `json:"status,omitempty"`
	DurationMS int64     `json:"duration_ms"`
	Usage      Usage     `json:"usage,omitempty"`
	CostMicro  int64     `json:"cost_microusd,omitempty"`
	Estimated  bool      `json:"estimated_cost,omitempty"`
}

// RouteResult includes the actual provider used and every attempted call.
type RouteResult struct {
	Response       Response  `json:"response"`
	UsedProviderID string    `json:"used_provider_id"`
	FallbackUsed   bool      `json:"fallback_used"`
	Attempts       []Attempt `json:"attempts"`
	CostMicroUSD   int64     `json:"cost_microusd"`
}

type Router struct {
	Lookup ProviderLookup
	Sleep  func(context.Context, time.Duration) error
}

func NewRouter(lookup ProviderLookup) *Router {
	return &Router{Lookup: lookup, Sleep: sleepContext}
}

func sleepContext(ctx context.Context, d time.Duration) error {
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

// Complete executes the deterministic route with bounded retries and fallback.
// Only transient provider failures trigger failover. Invalid credentials,
// invalid requests, permission errors, model refusals, invalid tool arguments
// and invalid model output stop immediately.
func (r *Router) Complete(ctx context.Context, route Route, req Request) (RouteResult, error) {
	if r == nil || r.Lookup == nil {
		return RouteResult{}, errors.New("provider router is not configured")
	}
	if err := route.Validate(); err != nil {
		return RouteResult{}, err
	}
	if len(req.Messages) == 0 {
		return RouteResult{}, &ProviderError{Kind: ErrInvalidRequest, Message: "messages required"}
	}
	ids := append([]string{route.Primary}, route.Fallbacks...)
	maxAttempts := route.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = len(ids)
	}
	runCtx := ctx
	cancel := func() {}
	if route.TotalTimeoutMS > 0 {
		runCtx, cancel = context.WithTimeout(ctx, time.Duration(route.TotalTimeoutMS)*time.Millisecond)
	}
	defer cancel()
	result := RouteResult{}
	var totalCost int64
	calls := 0
	var lastErr error
	required := append([]Capability{CapabilityChat}, route.RequiredCapabilities...)
	if len(req.Tools) > 0 {
		required = append(required, CapabilityToolCalling)
	}
	if len(req.ResponseSchema) > 0 {
		required = append(required, CapabilityStructuredOutput)
	}
	for _, m := range req.Messages {
		if len(m.Images) > 0 {
			required = append(required, CapabilityImageInput)
			break
		}
	}
	for providerIndex, id := range ids {
		if calls >= maxAttempts || runCtx.Err() != nil {
			break
		}
		provider, err := r.Lookup.Resolve(id)
		if err != nil {
			lastErr = &ProviderError{Kind: ErrUnavailable, Message: err.Error()}
			continue
		}
		cfg := provider.Config()
		if !cfg.Enabled {
			lastErr = &ProviderError{Kind: ErrUnavailable, Provider: string(cfg.Type), Model: cfg.Model, Message: "provider disabled"}
			continue
		}
		missing := missingCapabilities(provider.Capabilities(), required)
		if len(missing) > 0 {
			lastErr = &ProviderError{Kind: ErrUnsupported, Provider: string(cfg.Type), Model: cfg.Model, Message: "missing capability: " + missing[0]}
			continue
		}
		maxRetries := cfg.MaxRetries
		if maxRetries < 0 {
			maxRetries = 0
		}
		for retry := 0; retry <= maxRetries && calls < maxAttempts; retry++ {
			if err := runCtx.Err(); err != nil {
				if errors.Is(err, context.DeadlineExceeded) {
					lastErr = &ProviderError{Kind: ErrTimeout, Provider: string(cfg.Type), Model: cfg.Model, Message: "route deadline exceeded", Cause: err}
				} else {
					lastErr = err
				}
				break
			}
			started := time.Now()
			callCtx := acceptancebudget.WithRequestMeta(runCtx, acceptancebudget.RequestMeta{
				Retry: retry > 0, Fallback: providerIndex > 0, RouteID: route.ID,
			})
			response, callErr := provider.Complete(callCtx, req)
			attempt := Attempt{
				ProviderID: id, Provider: string(cfg.Type), Model: cfg.Model,
				DurationMS: time.Since(started).Milliseconds(),
			}
			if response.Model != "" {
				attempt.Model = response.Model
			}
			calls++
			if callErr == nil {
				attempt.Success = true
				attempt.Usage = response.Usage
				cost, estimated := routeCost(route, response.Usage)
				attempt.CostMicro, attempt.Estimated = cost, estimated
				totalCost += cost
				result.Attempts = append(result.Attempts, attempt)
				result.Response = response
				result.UsedProviderID = id
				result.FallbackUsed = providerIndex > 0
				result.CostMicroUSD = totalCost
				if route.MaxCostMicroUSD > 0 && totalCost > route.MaxCostMicroUSD {
					return result, fmt.Errorf("%w: %d > %d microUSD", ErrBudgetExceeded, totalCost, route.MaxCostMicroUSD)
				}
				return result, nil
			}
			pe := ClassifyError(callErr)
			if pe == nil {
				pe = &ProviderError{Kind: ErrUnavailable, Message: callErr.Error()}
			}
			attempt.ErrorKind, attempt.Status = pe.Kind, pe.Status
			result.Attempts = append(result.Attempts, attempt)
			lastErr = pe
			if !pe.Retryable() {
				return result, pe
			}
			// Retry only the same provider while its retry allowance remains.
			if retry < maxRetries && calls < maxAttempts {
				delay := time.Duration(50*(retry+1)) * time.Millisecond
				if err := r.sleep(runCtx, delay); err != nil {
					return result, &ProviderError{Kind: ErrTimeout, Provider: string(cfg.Type), Model: cfg.Model, Message: "route cancelled during retry backoff", Cause: err}
				}
			}
		}
	}
	if lastErr == nil {
		lastErr = &ProviderError{Kind: ErrUnavailable, Message: "no compatible provider available"}
	}
	return result, lastErr
}

func (r *Router) sleep(ctx context.Context, d time.Duration) error {
	if r.Sleep == nil {
		return sleepContext(ctx, d)
	}
	return r.Sleep(ctx, d)
}

func missingCapabilities(have Capabilities, required []Capability) []string {
	seen := map[Capability]bool{}
	missing := []string{}
	for _, cap := range required {
		if seen[cap] {
			continue
		}
		seen[cap] = true
		if !have.Supports(cap) {
			missing = append(missing, string(cap))
		}
	}
	return missing
}

// routeCost returns cost in micro-USD. Provider-reported cost is used when
// present and flagged as authoritative (estimated=false).
func routeCost(route Route, usage Usage) (int64, bool) {
	if usage.HasReportedCost && usage.ReportedCostUSD >= 0 {
		return int64(usage.ReportedCostUSD*1_000_000 + 0.5), false
	}
	return EstimateCost(usage, route.InputCostPerMillion, route.OutputCostPerMillion), true
}

// InMemoryLookup is a concurrency-safe ProviderLookup for tests and embedded
// use. Durable configuration lives in the provider store.
type InMemoryLookup struct {
	mu        sync.RWMutex
	providers map[string]Provider
}

func NewInMemoryLookup() *InMemoryLookup {
	return &InMemoryLookup{providers: map[string]Provider{}}
}

func (l *InMemoryLookup) Put(p Provider) {
	l.mu.Lock()
	l.providers[p.Config().ID] = p
	l.mu.Unlock()
}

func (l *InMemoryLookup) Resolve(id string) (Provider, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	p, ok := l.providers[id]
	if !ok {
		return nil, fmt.Errorf("provider %q not found", id)
	}
	return p, nil
}
