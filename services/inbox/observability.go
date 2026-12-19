package inbox

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"
	"time"

	"app/services"
	"app/services/observability"
)

type inboxTraceContextKey struct{}

type inboxTrace struct {
	TraceID      string
	RunID        string
	ParentSpanID string
}

func withInboxTrace(ctx context.Context, trace inboxTrace) context.Context {
	ctx = context.WithValue(ctx, inboxTraceContextKey{}, trace)
	return observability.WithTraceContext(ctx, observability.TraceContext{
		TraceID: trace.TraceID, RunID: trace.RunID, Workspace: "default", ParentSpanID: trace.ParentSpanID,
	})
}

func currentInboxTrace(ctx context.Context) (inboxTrace, bool) {
	trace, ok := ctx.Value(inboxTraceContextKey{}).(inboxTrace)
	return trace, ok && trace.TraceID != "" && trace.RunID != ""
}

func inboxRandomID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return strings.ReplaceAll(time.Now().UTC().Format("20060102150405.000000000"), ".", "")
	}
	return hex.EncodeToString(b)
}

func newInboxTrace() inboxTrace {
	traceID, err := observability.NewID()
	if err != nil || traceID == "" {
		traceID = inboxRandomID()
	}
	runID, err := observability.NewID()
	if err != nil || runID == "" {
		runID = inboxRandomID()
	}
	return inboxTrace{TraceID: traceID, RunID: runID}
}

func recordInboxSpan(ctx context.Context, workspace, gatewayID, channel, kind, name, status string, started time.Time, runErr error, attributes map[string]any) string {
	if !services.From(ctx).Features.OpenTelemetryEnabled {
		return ""
	}
	trace, _ := currentInboxTrace(ctx)
	if trace.TraceID == "" {
		trace = newInboxTrace()
	}
	spanID, err := observability.NewID()
	if err != nil {
		return ""
	}
	ended := time.Now().UTC()
	if started.IsZero() {
		started = ended
	}
	merged := map[string]any{"gateway_id": gatewayID, "channel": channel, "workspace": workspace}
	for key, value := range attributes {
		merged[key] = value
	}
	errorText := ""
	if runErr != nil {
		errorText = runErr.Error()
		if len(errorText) > 1000 {
			errorText = errorText[:1000]
		}
	}
	_ = observability.RecordTrace(ctx, observability.Trace{
		TraceID: trace.TraceID, SpanID: spanID, ParentSpanID: trace.ParentSpanID, RunID: trace.RunID,
		Workspace: workspace, Kind: kind, Name: name, Status: status,
		StartedAt: started, EndedAt: ended, DurationMS: ended.Sub(started).Milliseconds(),
		Attributes: merged, Error: errorText,
	})
	return spanID
}
