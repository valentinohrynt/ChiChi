package observability

import (
	"strings"
	"testing"
	"time"
)

func TestPercentileAndResources(t *testing.T) {
	values := []float64{10, 20, 30, 40, 100}
	if Percentile(values, 50) != 30 || Percentile(values, 95) != 100 || Percentile(values, 0) != 10 || Percentile(nil, 95) != 0 {
		t.Fatalf("percentiles: %v %v %v", Percentile(values, 50), Percentile(values, 95), Percentile(values, 0))
	}
	snapshot := CaptureResources()
	if snapshot.Goroutines <= 0 || snapshot.CPUCount <= 0 || snapshot.CapturedAt.IsZero() || snapshot.SysBytes == 0 {
		t.Fatalf("resource snapshot: %#v", snapshot)
	}
}

func TestTraceAndAuditRedaction(t *testing.T) {
	raw := "Authorization: Bearer topsecret123 password=hunter2 api_key='abc' https://user:pass@example.com sk_live_123456789 eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.signaturevalue"
	redacted := RedactString(raw)
	for _, secret := range []string{"topsecret123", "hunter2", "abc'", "user:pass", "sk_live_123456789", "signaturevalue"} {
		if strings.Contains(redacted, secret) {
			t.Fatalf("redaction missed %q in %q", secret, redacted)
		}
	}
	if !strings.Contains(redacted, "Bearer [redacted]") || !strings.Contains(redacted, "https://[redacted]@example.com") {
		t.Fatalf("redaction lost safe structure: %q", redacted)
	}
	value := RedactValue(map[string]any{
		"api_key": "secret-value", "provider": "openai",
		"nested": map[string]any{"token": "tok", "safe": "Bearer abc"},
	}).(map[string]any)
	if value["api_key"] != "[redacted]" || value["provider"] != "openai" {
		t.Fatalf("map redaction: %#v", value)
	}
	nested := value["nested"].(map[string]any)
	if nested["token"] != "[redacted]" || nested["safe"] != "Bearer [redacted]" {
		t.Fatalf("nested redaction: %#v", nested)
	}
}

func TestTraceValidation(t *testing.T) {
	valid := Trace{TraceID: "t", SpanID: "s", RunID: "r", Workspace: "ws", Kind: "agent", Status: "completed", StartedAt: time.Now().UTC()}
	if err := validateTrace(valid); err != nil {
		t.Fatal(err)
	}
	bad := []Trace{
		{TraceID: "t", SpanID: "s", RunID: "r", Workspace: "", Kind: "agent", Status: "completed"},
		{TraceID: "t", SpanID: "s", RunID: "r", Workspace: "ws", Kind: "unknown", Status: "completed"},
		{TraceID: "t", SpanID: "s", RunID: "r", Workspace: "ws", Kind: "agent", Status: "invalid"},
		{TraceID: "t", SpanID: "s", RunID: "r", Workspace: "ws", Kind: "agent", Status: "completed", InputTokens: -1},
	}
	for i, trace := range bad {
		if validateTrace(trace) == nil {
			t.Fatalf("invalid trace %d accepted", i)
		}
	}
}
