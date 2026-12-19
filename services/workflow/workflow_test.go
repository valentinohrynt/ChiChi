package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func def(nodes ...Node) Definition {
	return Definition{
		SchemaVersion: SchemaVersion, ID: "test-flow", Workspace: "ws", Name: "Test Flow", Version: 1,
		Trigger: Trigger{Type: "incoming_message"},
		Nodes:   nodes,
	}
}

func node(id, typ string, config map[string]any) Node {
	return Node{ID: id, Type: typ, Config: config}
}

func link(from, fromPort, to string) Edge {
	return Edge{From: from, FromPort: fromPort, To: to}
}

func TestDefinitionValidation(t *testing.T) {
	registry := BuiltinRegistry()
	good := def(node("start", "incoming_message", nil), node("end", "end", nil))
	good.Edges = []Edge{link("start", "out", "end")}
	if err := ValidateDefinition(good, registry); err != nil {
		t.Fatal(err)
	}

	// Literal secrets are rejected; references are allowed.
	secret := good.Clone()
	secret.Nodes[0].Config = map[string]any{"api_key": "sk-real-secret"}
	if err := ValidateDefinition(secret, registry); err == nil || !strings.Contains(err.Error(), "secret") {
		t.Fatalf("literal secret accepted: %v", err)
	}
	reference := good.Clone()
	reference.Nodes[0].Config = map[string]any{"api_key": "{{secret.openai}}"}
	if err := ValidateDefinition(reference, registry); err != nil {
		t.Fatalf("secret reference rejected: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*Definition)
	}{
		{"schema version", func(d *Definition) { d.SchemaVersion = "v0" }},
		{"trigger mismatch", func(d *Definition) { d.Trigger.Type = "manual_trigger" }},
		{"unknown node", func(d *Definition) { d.Nodes[1].Type = "arbitrary_code" }},
		{"duplicate node", func(d *Definition) { d.Nodes[1].ID = "start" }},
		{"missing edge node", func(d *Definition) { d.Edges[0].To = "missing" }},
		{"invalid port", func(d *Definition) { d.Edges[0].FromPort = "yes" }},
		{"unreachable", func(d *Definition) { d.Nodes = append(d.Nodes, node("orphan", "end", nil)) }},
		{"cycle without loop", func(d *Definition) {
			d.Nodes = []Node{node("start", "incoming_message", nil), node("a", "parallel", nil), node("b", "join", nil)}
			d.Edges = []Edge{link("start", "out", "a"), link("a", "out", "b"), link("b", "out", "a")}
		}},
		{"loop missing done", func(d *Definition) {
			d.Nodes = []Node{node("start", "incoming_message", nil), node("loop", "loop", map[string]any{"max_iterations": 2}), node("body", "parallel", nil)}
			d.Edges = []Edge{link("start", "out", "loop"), link("loop", "body", "body"), link("body", "out", "loop")}
		}},
		{"loop limit exceeded", func(d *Definition) {
			d.Limits.MaxLoopIterations = 2
			d.Nodes = []Node{node("start", "incoming_message", nil), node("loop", "loop", map[string]any{"max_iterations": 3}), node("body", "parallel", nil), node("end", "end", nil)}
			d.Edges = []Edge{link("start", "out", "loop"), link("loop", "body", "body"), link("body", "out", "loop"), link("loop", "done", "end")}
		}},
		{"side effect without permission", func(d *Definition) {
			d.Nodes = append(d.Nodes, node("send", "send_email", map[string]any{"message": "hi"}))
			d.Edges[0].To = "send"
			d.Edges = append(d.Edges, link("send", "out", "end"))
		}},
		{"side effect without approval", func(d *Definition) {
			d.Permissions.AllowExternalMutations = true
			d.Permissions.RequireApproval = true
			d.Nodes = append(d.Nodes, node("send", "send_email", map[string]any{"message": "hi"}))
			d.Edges[0].To = "send"
			d.Edges = append(d.Edges, link("send", "out", "end"))
		}},
		{"ungranted tool", func(d *Definition) {
			d.Nodes = append(d.Nodes, node("http", "http_request", map[string]any{"url": "https://example.com", "tool": "secret_tool"}))
			d.Edges[0].To = "http"
			d.Edges = append(d.Edges, link("http", "out", "end"))
			d.Permissions.AllowExternalMutations = true
		}},
		{"invalid condition", func(d *Definition) {
			d.Nodes = []Node{node("start", "incoming_message", nil), node("c", "condition", map[string]any{"condition": map[string]any{"path": "input.x", "operator": "eval"}}), node("end", "end", nil)}
			d.Edges = []Edge{link("start", "out", "c"), link("c", "true", "end")}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			candidate := good.Clone()
			tc.mutate(&candidate)
			if err := ValidateDefinition(candidate, registry); err == nil {
				t.Fatal("invalid definition accepted")
			}
		})
	}
}

func TestConditionalExecutionAndDebugEvents(t *testing.T) {
	d := def(node("start", "incoming_message", nil), node("cond", "condition", map[string]any{
		"condition": map[string]any{"path": "input.amount", "operator": "greater_than", "value": 100},
	}), node("high", "transform", map[string]any{"assignments": map[string]any{"tier": "high", "amount": "{{input.amount}}"}}),
		node("low", "end", nil), node("done", "end", map[string]any{"output": "{{variables.tier}}"}))
	d.Edges = []Edge{link("start", "out", "cond"), link("cond", "true", "high"), link("cond", "false", "low"), link("high", "out", "done")}
	store := NewMemoryStore()
	engine := NewEngine(BuiltinRegistry(), store)
	result, err := engine.Run(context.Background(), d, map[string]any{"amount": 150}, RunOptions{IdempotencyKey: "k1"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != StatusCompleted || result.State.NodeState["high"] != "completed" || result.State.NodeState["low"] != "skipped" {
		t.Fatalf("conditional result: %#v", result)
	}
	if result.State.Variables["tier"] != "high" || result.State.NodeOutputs["done"]["output"] != "high" {
		t.Fatalf("transform/end outputs: %#v", result.State.NodeOutputs)
	}
	kindCount := map[string]int{}
	for _, event := range result.Events {
		kindCount[event.Kind]++
	}
	if kindCount["node_completed"] < 4 || kindCount["run_completed"] != 1 {
		t.Fatalf("debug events missing: %#v", kindCount)
	}
	// Idempotent replay returns the same run without re-executing.
	again, err := engine.Run(context.Background(), d, map[string]any{"amount": 150}, RunOptions{IdempotencyKey: "k1"})
	if err != nil || again.RunID != result.RunID {
		t.Fatalf("idempotency failed: %v %#v", err, again.RunID)
	}
}

func TestParallelBranchesJoinAndRetry(t *testing.T) {
	d := def(node("start", "incoming_message", nil), node("fan", "parallel", nil), node("a", "agent", map[string]any{"agent_id": "a"}), node("b", "agent", map[string]any{"agent_id": "b"}), node("join", "join", nil), node("end", "end", nil))
	d.Edges = []Edge{link("start", "out", "fan"), link("fan", "out", "a"), link("fan", "out", "b"), link("a", "out", "join"), link("b", "out", "join"), link("join", "out", "end")}
	d.RetryPolicy = RetryPolicy{MaxRetries: 2, BackoffMS: 1}
	engine := NewEngine(BuiltinRegistry(), NewMemoryStore())
	engine.Sleep = func(context.Context, time.Duration) error { return nil }
	var attemptsA atomic.Int32
	var bDone atomic.Int32
	engine.RegisterHandler("agent", func(ctx context.Context, req HandlerRequest) (HandlerResult, error) {
		if req.Node.ID == "a" {
			attemptsA.Add(1)
			if attemptsA.Load() < 3 {
				return HandlerResult{}, &HandlerError{Class: "transient", Message: "retry me", Retryable: true}
			}
		} else {
			bDone.Add(1)
		}
		return HandlerResult{Output: map[string]any{"ok": true, "id": req.Node.ID}, Metadata: map[string]any{"provider": "fake", "tokens": 10}}, nil
	})
	result, err := engine.Run(context.Background(), d, map[string]any{"x": 1}, RunOptions{})
	if err != nil || result.Status != StatusCompleted {
		t.Fatalf("parallel run: %v %#v", err, result)
	}
	if attemptsA.Load() != 3 || bDone.Load() != 1 {
		t.Fatalf("retry/parallel counts: %d %d", attemptsA.Load(), bDone.Load())
	}
	if fmt.Sprint(result.State.NodeOutputs["join"]["count"]) != "2" {
		t.Fatalf("join did not receive both branches: %#v", result.State.NodeOutputs["join"])
	}
}

func TestApprovalResumeExpiryAndRejection(t *testing.T) {
	d := def(node("start", "incoming_message", nil), node("approve", "human_approval", map[string]any{"prompt": "Send?", "expires_in_seconds": 60}), node("send", "send_email", map[string]any{"message": "hello"}), node("rejected", "end", nil), node("done", "end", nil))
	d.Edges = []Edge{link("start", "out", "approve"), link("approve", "approved", "send"), link("send", "out", "done"), link("approve", "rejected", "rejected")}
	d.Permissions = Permissions{AllowExternalMutations: true, RequireApproval: true}
	store := NewMemoryStore()
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	engine := NewEngine(BuiltinRegistry(), store)
	engine.Now = func() time.Time { return now }
	engine.DefinitionResolver = func(context.Context, string, int) (Definition, error) { return d, nil }
	sent := 0
	engine.RegisterHandler("send_email", func(ctx context.Context, req HandlerRequest) (HandlerResult, error) {
		sent++
		return HandlerResult{Output: map[string]any{"sent": true}}, nil
	})
	run, err := engine.Run(context.Background(), d, map[string]any{"email": "a@example.com"}, RunOptions{})
	if err != nil || run.Status != StatusWaitingApproval || run.ApprovalID == "" {
		t.Fatalf("approval pause: %v %#v", err, run)
	}
	if sent != 0 {
		t.Fatal("side effect ran before approval")
	}
	resumed, err := engine.Resume(context.Background(), run.RunID, "approved", "operator")
	if err != nil || resumed.Status != StatusCompleted || sent != 1 {
		t.Fatalf("approved resume: %v %#v sent=%d", err, resumed, sent)
	}
	if _, err := engine.Resume(context.Background(), run.RunID, "approved", "operator"); err != nil || sent != 1 {
		t.Fatalf("terminal resume replayed side effect: %v sent=%d", err, sent)
	}

	// Rejection follows the rejected branch.
	rejected, err := engine.Run(context.Background(), d, map[string]any{}, RunOptions{})
	if err != nil {
		t.Fatal(err)
	}
	res, err := engine.Resume(context.Background(), rejected.RunID, "rejected", "operator")
	if err != nil || res.Status != StatusCompleted || res.State.NodeState["rejected"] != "completed" || res.State.NodeState["send"] != "skipped" {
		t.Fatalf("rejected resume: %v %#v", err, res)
	}
	// Expired approval cannot resume.
	expired, _ := engine.Run(context.Background(), d, map[string]any{}, RunOptions{})
	now = now.Add(2 * time.Minute)
	after, err := engine.Resume(context.Background(), expired.RunID, "approved", "operator")
	if err != nil || after.Status != StatusExpired {
		t.Fatalf("expiry: %v %#v", err, after)
	}
}

func TestBoundedLoopAndStepLimit(t *testing.T) {
	d := def(node("start", "incoming_message", nil), node("loop", "loop", map[string]any{"max_iterations": 3}), node("work", "agent", map[string]any{"agent_id": "a"}), node("end", "end", nil))
	d.Edges = []Edge{link("start", "out", "loop"), link("loop", "body", "work"), link("work", "out", "loop"), link("loop", "done", "end")}
	engine := NewEngine(BuiltinRegistry(), NewMemoryStore())
	count := 0
	engine.RegisterHandler("agent", func(_ context.Context, req HandlerRequest) (HandlerResult, error) {
		count++
		return HandlerResult{Output: map[string]any{"iteration": req.Variables["x"]}, Variables: map[string]any{"count": count}}, nil
	})
	res, err := engine.Run(context.Background(), d, map[string]any{"x": 1}, RunOptions{})
	if err != nil || res.Status != StatusCompleted {
		t.Fatalf("loop run: %v %#v", err, res)
	}
	if count != 3 || res.State.LoopIterations["loop"] != 3 || res.State.Variables["count"] != 3 {
		t.Fatalf("loop count=%d iterations=%#v vars=%#v", count, res.State.LoopIterations, res.State.Variables)
	}
	// Step limit prevents runaway execution.
	d.Limits.MaxSteps = 4
	failEngine := NewEngine(BuiltinRegistry(), NewMemoryStore())
	failEngine.RegisterHandler("agent", func(_ context.Context, _ HandlerRequest) (HandlerResult, error) {
		return HandlerResult{Output: map[string]any{"ok": true}}, nil
	})
	res, err = failEngine.Run(context.Background(), d, nil, RunOptions{})
	if err != nil || res.Status != StatusFailed || !strings.Contains(res.Error, "step limit") {
		t.Fatalf("step limit: %v %#v", err, res)
	}
}

func TestPauseResumeAndHandlerErrorClassification(t *testing.T) {
	d := def(node("start", "incoming_message", nil), node("agent", "agent", map[string]any{"agent_id": "a"}), node("end", "end", nil))
	d.Edges = []Edge{link("start", "out", "agent"), link("agent", "out", "end")}
	engine := NewEngine(BuiltinRegistry(), NewMemoryStore())
	engine.DefinitionResolver = func(context.Context, string, int) (Definition, error) { return d, nil }
	calls := 0
	engine.RegisterHandler("agent", func(_ context.Context, _ HandlerRequest) (HandlerResult, error) {
		calls++
		return HandlerResult{Output: map[string]any{"partial": true}, Pause: true}, nil
	})
	res, err := engine.Run(context.Background(), d, nil, RunOptions{})
	if err != nil || res.Status != StatusPaused || calls != 1 {
		t.Fatalf("pause: %v %#v", err, res)
	}
	res, err = engine.Resume(context.Background(), res.RunID, "", "")
	if err != nil || res.Status != StatusCompleted || calls != 1 {
		t.Fatalf("resume paused: %v %#v calls=%d", err, res, calls)
	}
	// Non-retryable handler errors fail without fallback.
	fail := NewEngine(BuiltinRegistry(), NewMemoryStore())
	fail.RegisterHandler("agent", func(context.Context, HandlerRequest) (HandlerResult, error) {
		return HandlerResult{}, &HandlerError{Class: "validation", Message: "bad", Retryable: false}
	})
	res, err = fail.Run(context.Background(), d, nil, RunOptions{})
	if err != nil || res.Status != StatusFailed || !strings.Contains(res.Error, "validation") {
		t.Fatalf("handler failure: %v %#v", err, res)
	}
	if !errors.Is(context.Canceled, context.Canceled) {
		t.Fatal("unreachable")
	}
}

func TestTemplatesExchangeAndVersionRejection(t *testing.T) {
	templates := BuiltinTemplates()
	if len(templates) != 14 {
		t.Fatalf("expected 14 templates, got %d", len(templates))
	}
	defs := make([]Definition, 0, len(templates))
	for _, template := range templates {
		if err := validateTemplate(template); err != nil {
			t.Fatal(err)
		}
		instance, err := InstantiateTemplate(template, "ws-a", "wf-"+template.ID, "")
		if err != nil {
			t.Fatal(err)
		}
		if instance.Workspace != "ws-a" || instance.Version != 0 {
			t.Fatalf("instantiate: %#v", instance)
		}
		defs = append(defs, instance)
	}
	bundle, err := Export(defs[:2])
	if err != nil {
		t.Fatal(err)
	}
	// Deterministic key ordering and no literal secrets in exported JSON.
	imported, err := Import(bundle, BuiltinRegistry())
	if err != nil || len(imported) != 2 || imported[0].Version != 0 {
		t.Fatalf("import: %v %#v", err, imported)
	}
	if strings.Contains(string(bundle), "sk-") || strings.Contains(string(bundle), "api_key") {
		t.Fatalf("secret-like field exported: %s", bundle)
	}
	var raw map[string]any
	if json.Unmarshal(bundle, &raw) != nil || raw["bundle_version"] != BundleVersion {
		t.Fatalf("bundle format: %#v", raw)
	}
	if _, err := Import([]byte(`{"bundle_version":"v999","exported_at":"2026-01-01T00:00:00Z","workflows":[]}`), BuiltinRegistry()); err == nil {
		t.Fatal("unsupported bundle version accepted")
	}
	bad := defs[0].Clone()
	bad.Metadata = map[string]any{"api_key": "literal-secret"}
	if _, err := Export([]Definition{bad}); err == nil {
		t.Fatal("secret exported")
	}
	preview, _, err := PreviewImport(bundle, BuiltinRegistry(), []WorkflowSummary{{ID: defs[0].ID, LatestVersion: 2}})
	if err != nil || len(preview) != 2 || preview[0].Action != "update" || preview[1].Action != "create" {
		t.Fatalf("preview: %v %#v", err, preview)
	}
}
