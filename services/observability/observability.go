// Package observability records workspace-scoped execution traces, audit
// events, cost/performance analytics and lightweight resource snapshots.
package observability

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"go.laravel.com/crypt"
	"go.laravel.com/db"

	"app/services/runtimeoptions"
)

func NewID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// TraceContext carries the active correlation identifiers across application
// packages without coupling them to a telemetry backend.
type TraceContext struct {
	TraceID      string
	RunID        string
	Workspace    string
	ParentSpanID string
}

type traceContextKey struct{}

func WithTraceContext(ctx context.Context, trace TraceContext) context.Context {
	return context.WithValue(ctx, traceContextKey{}, trace)
}

func TraceContextFrom(ctx context.Context) (TraceContext, bool) {
	trace, ok := ctx.Value(traceContextKey{}).(TraceContext)
	return trace, ok && trace.TraceID != "" && trace.RunID != ""
}

var redactionPatterns = []struct {
	pattern     *regexp.Regexp
	replacement string
}{
	{regexp.MustCompile(`(?i)(bearer\s+)[A-Za-z0-9._~+/=-]+`), `${1}[redacted]`},
	{regexp.MustCompile(`(?i)(basic\s+)[A-Za-z0-9+/=]{8,}`), `${1}[redacted]`},
	{regexp.MustCompile(`(?i)\b((?:api[_-]?key|access[_-]?token|refresh[_-]?token|client[_-]?secret|password|secret|token)\s*[:=]\s*)("[^"]*"|'[^']*'|[^\s,;]+)`), `${1}[redacted]`},
	{regexp.MustCompile(`(?i)\b((?:sk|pk|whsec|rk)[_-])[A-Za-z0-9_-]{8,}\b`), `${1}[redacted]`},
	{regexp.MustCompile(`eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}`), `[redacted]`},
	{regexp.MustCompile(`(?i)(https?://)[^/\s:@]+:[^/\s@]+@`), `${1}[redacted]@`},
}

// RedactString removes common credential shapes from diagnostic text without
// altering ordinary business identifiers.
func RedactString(value string) string {
	for _, item := range redactionPatterns {
		value = item.pattern.ReplaceAllString(value, item.replacement)
	}
	return value
}

func sensitiveKey(key string) bool {
	lower := strings.ToLower(strings.TrimSpace(key))
	for _, part := range []string{"secret", "password", "passwd", "token", "api_key", "apikey", "authorization", "credential", "private_key"} {
		if strings.Contains(lower, part) {
			return true
		}
	}
	return false
}

func RedactValue(value any) any {
	return redactValueDepth(value, 0)
}

func redactValueDepth(value any, depth int) any {
	if depth > 8 {
		return "[redacted]"
	}
	switch typed := value.(type) {
	case string:
		return RedactString(typed)
	case map[string]any:
		out := make(map[string]any, len(typed))
		for key, item := range typed {
			if sensitiveKey(key) {
				out[key] = "[redacted]"
				continue
			}
			out[key] = redactValueDepth(item, depth+1)
		}
		return out
	case map[string]string:
		out := make(map[string]any, len(typed))
		for key, item := range typed {
			if sensitiveKey(key) {
				out[key] = "[redacted]"
				continue
			}
			out[key] = RedactString(item)
		}
		return out
	case []any:
		out := make([]any, len(typed))
		for i, item := range typed {
			out[i] = redactValueDepth(item, depth+1)
		}
		return out
	case []string:
		out := make([]string, len(typed))
		for i, item := range typed {
			out[i] = RedactString(item)
		}
		return out
	default:
		return value
	}
}

func truncateUTF8Bytes(value string, max int) string {
	if len(value) <= max {
		return value
	}
	value = value[:max]
	for len(value) > 0 && !utf8.ValidString(value) {
		value = value[:len(value)-1]
	}
	return value
}

type Trace struct {
	ID              string         `json:"id,omitempty"`
	TraceID         string         `json:"trace_id"`
	SpanID          string         `json:"span_id"`
	ParentSpanID    string         `json:"parent_span_id,omitempty"`
	RunID           string         `json:"run_id"`
	Workspace       string         `json:"workspace"`
	WorkflowID      string         `json:"workflow_id,omitempty"`
	WorkflowVersion int            `json:"workflow_version,omitempty"`
	AgentID         string         `json:"agent_id,omitempty"`
	AgentRevision   string         `json:"agent_revision,omitempty"`
	Kind            string         `json:"kind"`
	Name            string         `json:"name,omitempty"`
	Status          string         `json:"status"`
	Provider        string         `json:"provider,omitempty"`
	Model           string         `json:"model,omitempty"`
	StartedAt       time.Time      `json:"started_at"`
	EndedAt         time.Time      `json:"ended_at,omitempty"`
	DurationMS      int64          `json:"duration_ms,omitempty"`
	InputTokens     int64          `json:"input_tokens,omitempty"`
	OutputTokens    int64          `json:"output_tokens,omitempty"`
	CachedTokens    int64          `json:"cached_tokens,omitempty"`
	EmbeddingTokens int64          `json:"embedding_tokens,omitempty"`
	CostMicroUSD    int64          `json:"cost_microusd,omitempty"`
	CostReported    bool           `json:"cost_reported,omitempty"`
	Attributes      map[string]any `json:"attributes,omitempty"`
	Error           string         `json:"error,omitempty"`
}

var traceKinds = map[string]bool{
	"workflow": true, "agent": true, "node": true, "model_call": true, "tool_call": true, "delegation": true,
	"retrieval": true, "human_approval": true, "retry": true, "resume": true, "gateway": true, "http_request": true,
	"runtime": true, "checkpoint": true,
}

func validTraceStatus(status string) bool {
	switch status {
	case "pending", "running", "completed", "failed", "cancelled", "waiting_approval", "paused", "skipped", "expired":
		return true
	default:
		return false
	}
}

func validWorkspace(workspace string) bool {
	return strings.TrimSpace(workspace) != "" && len(workspace) <= 64
}

func validateTrace(t Trace) error {
	if !validWorkspace(t.Workspace) || len(t.TraceID) == 0 || len(t.TraceID) > 64 || len(t.SpanID) == 0 || len(t.SpanID) > 64 ||
		len(t.RunID) == 0 || len(t.RunID) > 128 || len(t.ParentSpanID) > 64 || !traceKinds[t.Kind] || !validTraceStatus(t.Status) ||
		len(t.WorkflowID) > 64 || len(t.AgentID) > 64 || len(t.AgentRevision) > 64 || len(t.Name) > 128 ||
		len(t.Provider) > 32 || len(t.Model) > 191 || len(t.Error) > 2000 {
		return errors.New("invalid execution trace")
	}
	if t.StartedAt.IsZero() {
		return errors.New("trace start time required")
	}
	if !t.EndedAt.IsZero() && t.EndedAt.Before(t.StartedAt) {
		return errors.New("trace end before start")
	}
	if t.InputTokens < 0 || t.OutputTokens < 0 || t.CachedTokens < 0 || t.EmbeddingTokens < 0 || t.CostMicroUSD < 0 || t.DurationMS < 0 {
		return errors.New("trace metrics must be non-negative")
	}
	return nil
}

type traceRow struct {
	ID              int64      `db:"id"`
	TraceID         string     `db:"trace_id"`
	SpanID          string     `db:"span_id"`
	ParentSpanID    *string    `db:"parent_span_id"`
	RunID           string     `db:"run_id"`
	Workspace       string     `db:"workspace"`
	WorkflowID      string     `db:"workflow_id"`
	WorkflowVersion int        `db:"workflow_version"`
	AgentID         string     `db:"agent_id"`
	AgentRevision   string     `db:"agent_revision"`
	Kind            string     `db:"kind"`
	Name            string     `db:"name"`
	Status          string     `db:"status"`
	Provider        string     `db:"provider"`
	Model           string     `db:"model"`
	StartedAt       time.Time  `db:"started_at"`
	EndedAt         *time.Time `db:"ended_at"`
	DurationMS      int64      `db:"duration_ms"`
	InputTokens     int64      `db:"input_tokens"`
	OutputTokens    int64      `db:"output_tokens"`
	CachedTokens    int64      `db:"cached_tokens"`
	EmbeddingTokens int64      `db:"embedding_tokens"`
	CostMicroUSD    int64      `db:"cost_microusd"`
	CostReported    bool       `db:"cost_reported"`
	Ciphertext      string     `db:"ciphertext"`
}

type traceDetails struct {
	Attributes map[string]any `json:"attributes,omitempty"`
	Error      string         `json:"error,omitempty"`
}

func RecordTrace(ctx context.Context, trace Trace) error {
	trace.Error = truncateUTF8Bytes(RedactString(trace.Error), 2000)
	if trace.Attributes != nil {
		trace.Attributes = RedactValue(trace.Attributes).(map[string]any)
	}
	if deployment := strings.TrimSpace(runtimeoptions.Get("CHICHI_DEPLOYMENT_ID")); deployment != "" {
		if trace.Attributes == nil {
			trace.Attributes = map[string]any{}
		}
		if _, exists := trace.Attributes["deployment_id"]; !exists {
			trace.Attributes["deployment_id"] = deployment
		}
	}
	if err := validateTrace(trace); err != nil {
		return err
	}
	if trace.EndedAt.IsZero() && trace.DurationMS > 0 {
		trace.EndedAt = trace.StartedAt.Add(time.Duration(trace.DurationMS) * time.Millisecond)
	}
	if trace.DurationMS == 0 && !trace.EndedAt.IsZero() {
		trace.DurationMS = trace.EndedAt.Sub(trace.StartedAt).Milliseconds()
	}
	detailsRaw, err := json.Marshal(traceDetails{Attributes: trace.Attributes, Error: trace.Error})
	if err != nil || len(detailsRaw) > 64*1024 {
		return errors.New("trace details too large or invalid")
	}
	sealed, err := crypt.EncryptString(ctx, string(detailsRaw))
	if err != nil {
		return err
	}
	var parent any
	if trace.ParentSpanID != "" {
		parent = trace.ParentSpanID
	}
	var ended any
	if !trace.EndedAt.IsZero() {
		ended = trace.EndedAt
	}
	_, err = db.Exec(ctx, "insert into chichi_execution_traces (trace_id,span_id,parent_span_id,run_id,workspace,workflow_id,workflow_version,agent_id,agent_revision,kind,name,status,provider,model,started_at,ended_at,duration_ms,input_tokens,output_tokens,cached_tokens,embedding_tokens,cost_microusd,cost_reported,ciphertext) values (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
		trace.TraceID, trace.SpanID, parent, trace.RunID, trace.Workspace, trace.WorkflowID, trace.WorkflowVersion,
		trace.AgentID, trace.AgentRevision, trace.Kind, trace.Name, trace.Status, trace.Provider, trace.Model,
		trace.StartedAt, ended, trace.DurationMS, trace.InputTokens, trace.OutputTokens, trace.CachedTokens,
		trace.EmbeddingTokens, trace.CostMicroUSD, trace.CostReported, sealed)
	return err
}

func decodeTrace(ctx context.Context, row traceRow) (Trace, error) {
	trace := Trace{
		ID: strconv.FormatInt(row.ID, 10), TraceID: row.TraceID, SpanID: row.SpanID, RunID: row.RunID,
		Workspace: row.Workspace, WorkflowID: row.WorkflowID, WorkflowVersion: row.WorkflowVersion,
		AgentID: row.AgentID, AgentRevision: row.AgentRevision, Kind: row.Kind, Name: row.Name, Status: row.Status,
		Provider: row.Provider, Model: row.Model, StartedAt: row.StartedAt,
		DurationMS: row.DurationMS, InputTokens: row.InputTokens, OutputTokens: row.OutputTokens,
		CachedTokens: row.CachedTokens, EmbeddingTokens: row.EmbeddingTokens, CostMicroUSD: row.CostMicroUSD, CostReported: row.CostReported,
	}
	if row.ParentSpanID != nil {
		trace.ParentSpanID = *row.ParentSpanID
	}
	if row.EndedAt != nil {
		trace.EndedAt = *row.EndedAt
	}
	raw, err := crypt.DecryptString(ctx, row.Ciphertext)
	if err != nil {
		return Trace{}, err
	}
	var details traceDetails
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &details); err != nil {
			return Trace{}, errors.New("trace details corrupted")
		}
	}
	trace.Attributes, trace.Error = details.Attributes, details.Error
	return trace, nil
}

const traceColumns = "id,trace_id,span_id,parent_span_id,run_id,workspace,workflow_id,workflow_version,agent_id,agent_revision,kind,name,status,provider,model,started_at,ended_at,duration_ms,input_tokens,output_tokens,cached_tokens,embedding_tokens,cost_microusd,cost_reported,ciphertext"

func ListTrace(ctx context.Context, workspace, traceID string) ([]Trace, error) {
	if !validWorkspace(workspace) || traceID == "" || len(traceID) > 64 {
		return nil, errors.New("invalid trace query")
	}
	rows, err := db.Select[traceRow](ctx, "select "+traceColumns+" from chichi_execution_traces where workspace=? and trace_id=? order by started_at asc,id asc limit 1000", workspace, traceID)
	if err != nil {
		return nil, err
	}
	out := make([]Trace, 0, len(rows))
	for _, row := range rows {
		trace, err := decodeTrace(ctx, row)
		if err != nil {
			return nil, err
		}
		out = append(out, trace)
	}
	return out, nil
}

func ListRunTrace(ctx context.Context, workspace, runID string) ([]Trace, error) {
	if !validWorkspace(workspace) || runID == "" || len(runID) > 128 {
		return nil, errors.New("invalid trace query")
	}
	rows, err := db.Select[traceRow](ctx, "select "+traceColumns+" from chichi_execution_traces where workspace=? and run_id=? order by started_at asc,id asc limit 1000", workspace, runID)
	if err != nil {
		return nil, err
	}
	out := make([]Trace, 0, len(rows))
	for _, row := range rows {
		trace, err := decodeTrace(ctx, row)
		if err != nil {
			return nil, err
		}
		out = append(out, trace)
	}
	return out, nil
}

type AuditEvent struct {
	ID           int64          `json:"id,omitempty"`
	Workspace    string         `json:"workspace"`
	Actor        string         `json:"actor"`
	Action       string         `json:"action"`
	ResourceType string         `json:"resource_type"`
	ResourceID   string         `json:"resource_id,omitempty"`
	Outcome      string         `json:"outcome"`
	Details      map[string]any `json:"details,omitempty"`
	CreatedAt    time.Time      `json:"created_at"`
}

func RecordAudit(ctx context.Context, event AuditEvent) error {
	if !validWorkspace(event.Workspace) || strings.TrimSpace(event.Actor) == "" || len(event.Actor) > 64 ||
		strings.TrimSpace(event.Action) == "" || len(event.Action) > 64 || strings.TrimSpace(event.ResourceType) == "" ||
		len(event.ResourceType) > 64 || len(event.ResourceID) > 128 || (event.Outcome != "success" && event.Outcome != "failure" && event.Outcome != "denied") {
		return errors.New("invalid audit event")
	}
	details := event.Details
	if details == nil {
		details = map[string]any{}
	}
	details = RedactValue(details).(map[string]any)
	raw, err := json.Marshal(details)
	if err != nil || len(raw) > 64*1024 {
		return errors.New("audit details too large or invalid")
	}
	sealed, err := crypt.EncryptString(ctx, string(raw))
	if err != nil {
		return err
	}
	created := event.CreatedAt
	if created.IsZero() {
		created = time.Now().UTC()
	}
	_, err = db.Exec(ctx, "insert into chichi_audit_events (workspace,actor,action,resource_type,resource_id,outcome,ciphertext,created_at) values (?,?,?,?,?,?,?,?)",
		event.Workspace, event.Actor, event.Action, event.ResourceType, event.ResourceID, event.Outcome, sealed, created)
	return err
}

type AuditFilter struct {
	Workspace    string
	Actor        string
	Action       string
	ResourceType string
	ResourceID   string
	From         *time.Time
	To           *time.Time
	Limit        int
}

type auditRow struct {
	ID           int64     `db:"id"`
	Workspace    string    `db:"workspace"`
	Actor        string    `db:"actor"`
	Action       string    `db:"action"`
	ResourceType string    `db:"resource_type"`
	ResourceID   string    `db:"resource_id"`
	Outcome      string    `db:"outcome"`
	Ciphertext   string    `db:"ciphertext"`
	CreatedAt    time.Time `db:"created_at"`
}

func ListAudit(ctx context.Context, filter AuditFilter) ([]AuditEvent, error) {
	if !validWorkspace(filter.Workspace) {
		return nil, errors.New("workspace required")
	}
	limit := filter.Limit
	if limit == 0 {
		limit = 100
	}
	if limit < 1 || limit > 500 {
		return nil, errors.New("invalid audit limit")
	}
	query := "select id,workspace,actor,action,resource_type,resource_id,outcome,ciphertext,created_at from chichi_audit_events where workspace=?"
	args := []any{filter.Workspace}
	if filter.Actor != "" {
		query += " and actor=?"
		args = append(args, filter.Actor)
	}
	if filter.Action != "" {
		query += " and action=?"
		args = append(args, filter.Action)
	}
	if filter.ResourceType != "" {
		query += " and resource_type=?"
		args = append(args, filter.ResourceType)
	}
	if filter.ResourceID != "" {
		query += " and resource_id=?"
		args = append(args, filter.ResourceID)
	}
	if filter.From != nil {
		query += " and created_at>=?"
		args = append(args, *filter.From)
	}
	if filter.To != nil {
		query += " and created_at<?"
		args = append(args, *filter.To)
	}
	query += " order by created_at desc,id desc limit ?"
	args = append(args, limit)
	rows, err := db.Select[auditRow](ctx, query, args...)
	if err != nil {
		return nil, err
	}
	out := make([]AuditEvent, 0, len(rows))
	for _, row := range rows {
		event := AuditEvent{ID: row.ID, Workspace: row.Workspace, Actor: row.Actor, Action: row.Action, ResourceType: row.ResourceType, ResourceID: row.ResourceID, Outcome: row.Outcome, CreatedAt: row.CreatedAt}
		raw, err := crypt.DecryptString(ctx, row.Ciphertext)
		if err != nil {
			return nil, err
		}
		if raw != "" && raw != "null" {
			if err := json.Unmarshal([]byte(raw), &event.Details); err != nil {
				return nil, errors.New("audit details corrupted")
			}
		}
		out = append(out, event)
	}
	return out, nil
}

type UsageRow struct {
	Provider              string  `db:"provider" json:"provider"`
	Model                 string  `db:"model" json:"model"`
	Calls                 int64   `db:"calls" json:"calls"`
	InputTokens           int64   `db:"input_tokens" json:"input_tokens"`
	OutputTokens          int64   `db:"output_tokens" json:"output_tokens"`
	CachedTokens          int64   `db:"cached_tokens" json:"cached_tokens"`
	EmbeddingTokens       int64   `db:"embedding_tokens" json:"embedding_tokens"`
	ReportedCostMicroUSD  int64   `db:"reported_cost_microusd" json:"reported_cost_microusd"`
	EstimatedCostMicroUSD int64   `db:"estimated_cost_microusd" json:"estimated_cost_microusd"`
	Errors                int64   `db:"errors" json:"errors"`
	AverageLatencyMS      float64 `db:"average_latency_ms" json:"average_latency_ms"`
}

type UsageSummary struct {
	From                  time.Time  `json:"from"`
	To                    time.Time  `json:"to"`
	Rows                  []UsageRow `json:"rows"`
	TotalCalls            int64      `json:"total_calls"`
	TotalTokens           int64      `json:"total_tokens"`
	ReportedCostMicroUSD  int64      `json:"reported_cost_microusd"`
	EstimatedCostMicroUSD int64      `json:"estimated_cost_microusd"`
}

// UsageByModel reports provider/model token costs in a window, keeping
// provider-reported and locally estimated costs separate.
func UsageByModel(ctx context.Context, workspace string, from, to time.Time) (UsageSummary, error) {
	summary := UsageSummary{From: from, To: to, Rows: []UsageRow{}}
	if !validWorkspace(workspace) || from.IsZero() || to.IsZero() || !to.After(from) || to.Sub(from) > 366*24*time.Hour {
		return summary, errors.New("invalid usage window")
	}
	rows, err := db.Select[UsageRow](ctx, `select provider,model,count(*) as calls,
		coalesce(sum(input_tokens),0) as input_tokens,coalesce(sum(output_tokens),0) as output_tokens,
		coalesce(sum(cached_tokens),0) as cached_tokens,coalesce(sum(embedding_tokens),0) as embedding_tokens,
		coalesce(sum(case when cost_reported then cost_microusd else 0 end),0) as reported_cost_microusd,
		coalesce(sum(case when cost_reported then 0 else cost_microusd end),0) as estimated_cost_microusd,
		coalesce(sum(case when status='failed' then 1 else 0 end),0) as errors,
		coalesce(avg(duration_ms),0) as average_latency_ms
		from chichi_execution_traces where workspace=? and started_at>=? and started_at<? and kind='model_call' group by provider,model order by calls desc,provider,model limit 200`, workspace, from, to)
	if err != nil {
		return summary, err
	}
	summary.Rows = rows
	for _, row := range rows {
		summary.TotalCalls += row.Calls
		summary.TotalTokens += row.InputTokens + row.OutputTokens + row.CachedTokens + row.EmbeddingTokens
		summary.ReportedCostMicroUSD += row.ReportedCostMicroUSD
		summary.EstimatedCostMicroUSD += row.EstimatedCostMicroUSD
	}
	return summary, nil
}

type BreakdownRow struct {
	Key              string  `db:"bucket_key" json:"key"`
	Calls            int64   `db:"calls" json:"calls"`
	Errors           int64   `db:"errors" json:"errors"`
	CostMicroUSD     int64   `db:"cost_microusd" json:"cost_microusd"`
	AverageLatencyMS float64 `db:"average_latency_ms" json:"average_latency_ms"`
	P95LatencyMS     float64 `db:"p95_latency_ms" json:"p95_latency_ms"`
}

// Breakdown aggregates by an allowlisted dimension: agent, workflow, node, kind or channel/provider.
func Breakdown(ctx context.Context, workspace string, dimension string, from, to time.Time) ([]BreakdownRow, error) {
	if !validWorkspace(workspace) || from.IsZero() || to.IsZero() || !to.After(from) {
		return nil, errors.New("invalid breakdown window")
	}
	column := ""
	switch dimension {
	case "agent":
		column = "agent_id"
	case "workflow":
		column = "workflow_id"
	case "node":
		column = "name"
	case "kind":
		column = "kind"
	case "channel":
		column = "provider"
	default:
		return nil, errors.New("unsupported breakdown dimension")
	}
	filter := ""
	if dimension == "agent" {
		// Agent breakdown represents completed/attempted agent runs, not the
		// nested model/tool spans that repeat the same usage and cost.
		filter = " and kind='agent'"
	}
	query := "select coalesce(" + column + ",'') as bucket_key,count(*) as calls,coalesce(sum(case when status='failed' then 1 else 0 end),0) as errors,coalesce(sum(cost_microusd),0) as cost_microusd,coalesce(avg(duration_ms),0) as average_latency_ms from chichi_execution_traces where workspace=? and started_at>=? and started_at<?" + filter + " group by " + column + " order by calls desc limit 100"
	rows, err := db.Select[BreakdownRow](ctx, query, workspace, from, to)
	if err != nil {
		return nil, err
	}
	// P95 per bucket is computed from a bounded sample when available.
	for i := range rows {
		samples, err := db.Select[struct {
			DurationMS int64 `db:"duration_ms"`
		}](ctx, "select duration_ms from chichi_execution_traces where workspace=? and started_at>=? and started_at<? and coalesce("+column+",'')=?"+filter+" order by duration_ms asc limit 2000", workspace, from, to, rows[i].Key)
		if err == nil {
			durations := make([]float64, len(samples))
			for j, sample := range samples {
				durations[j] = float64(sample.DurationMS)
			}
			rows[i].P95LatencyMS = Percentile(durations, 95)
		}
	}
	return rows, nil
}

func Percentile(values []float64, percentile float64) float64 {
	if len(values) == 0 {
		return 0
	}
	if percentile <= 0 {
		percentile = 0
	}
	if percentile > 100 {
		percentile = 100
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	// Nearest-rank percentile.
	rank := int(math.Ceil(percentile/100.0*float64(len(sorted)))) - 1
	if rank < 0 {
		rank = 0
	}
	if rank >= len(sorted) {
		rank = len(sorted) - 1
	}
	return sorted[rank]
}

type PerformanceReport struct {
	WindowMinutes       int     `json:"window_minutes"`
	Calls               int64   `json:"calls"`
	Errors              int64   `json:"errors"`
	ErrorRate           float64 `json:"error_rate"`
	ThroughputPerMinute float64 `json:"throughput_per_minute"`
	P50LatencyMS        float64 `json:"p50_latency_ms"`
	P95LatencyMS        float64 `json:"p95_latency_ms"`
	P99LatencyMS        float64 `json:"p99_latency_ms"`
	AverageLatencyMS    float64 `json:"average_latency_ms"`
}

func Performance(ctx context.Context, workspace string, from, to time.Time) (PerformanceReport, error) {
	report := PerformanceReport{WindowMinutes: int(to.Sub(from).Minutes())}
	if !validWorkspace(workspace) || from.IsZero() || to.IsZero() || !to.After(from) || to.Sub(from) > 30*24*time.Hour {
		return report, errors.New("invalid performance window")
	}
	rows, err := db.Select[struct {
		DurationMS int64  `db:"duration_ms"`
		Status     string `db:"status"`
	}](ctx, "select duration_ms,status from chichi_execution_traces where workspace=? and started_at>=? and started_at<? order by started_at desc limit 5000", workspace, from, to)
	if err != nil {
		return report, err
	}
	durations := make([]float64, 0, len(rows))
	total := 0.0
	for _, row := range rows {
		report.Calls++
		durations = append(durations, float64(row.DurationMS))
		total += float64(row.DurationMS)
		if row.Status == "failed" || row.Status == "expired" {
			report.Errors++
		}
	}
	if report.Calls > 0 {
		report.P50LatencyMS = Percentile(durations, 50)
		report.P95LatencyMS = Percentile(durations, 95)
		report.P99LatencyMS = Percentile(durations, 99)
		report.AverageLatencyMS = total / float64(report.Calls)
		report.ErrorRate = float64(report.Errors) / float64(report.Calls)
	}
	minutes := to.Sub(from).Minutes()
	if minutes > 0 {
		report.ThroughputPerMinute = float64(report.Calls) / minutes
	}
	return report, nil
}

type ResourceSnapshot struct {
	CapturedAt      time.Time `json:"captured_at"`
	Goroutines      int       `json:"goroutines"`
	AllocBytes      uint64    `json:"alloc_bytes"`
	HeapAllocBytes  uint64    `json:"heap_alloc_bytes"`
	HeapSysBytes    uint64    `json:"heap_sys_bytes"`
	StackInUseBytes uint64    `json:"stack_inuse_bytes"`
	SysBytes        uint64    `json:"sys_bytes"`
	NumGC           uint32    `json:"num_gc"`
	CPUCount        int       `json:"cpu_count"`
}

// CaptureResources returns a lightweight runtime snapshot for the current
// process. Cluster-wide resources are intentionally left to external monitors.
func CaptureResources() ResourceSnapshot {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	return ResourceSnapshot{
		CapturedAt: time.Now().UTC(), Goroutines: runtime.NumGoroutine(), AllocBytes: mem.Alloc,
		HeapAllocBytes: mem.HeapAlloc, HeapSysBytes: mem.HeapSys, StackInUseBytes: mem.StackInuse,
		SysBytes: mem.Sys, NumGC: mem.NumGC, CPUCount: runtime.NumCPU(),
	}
}
