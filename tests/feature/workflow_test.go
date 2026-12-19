package feature_test

import (
	"context"
	"testing"

	"app/services/workflow"
	"app/tests"
)

func TestWorkflowVersionsRollbackAndDurableApproval(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	def := workflow.Definition{
		SchemaVersion: workflow.SchemaVersion, ID: "approval-flow", Workspace: "default", Name: "Approval Flow",
		Trigger: workflow.Trigger{Type: "incoming_message"},
		Nodes: []workflow.Node{
			{ID: "start", Type: "incoming_message"},
			{ID: "approve", Type: "human_approval", Config: map[string]any{"prompt": "Send email?"}},
			{ID: "send", Type: "send_email", Config: map[string]any{"message": "Hello"}},
			{ID: "end", Type: "end"},
		},
		Edges: []workflow.Edge{
			{From: "start", To: "approve"},
			{From: "approve", FromPort: "approved", To: "send"},
			{From: "send", To: "end"},
		},
		Permissions: workflow.Permissions{AllowExternalMutations: true, RequireApproval: true},
	}
	store := workflow.NewDBDefinitionStore()
	v1, err := store.Publish(ctx, def, "author", "initial")
	if err != nil || v1 != 1 {
		t.Fatalf("publish v1: %d %v", v1, err)
	}
	def.Name = "Approval Flow v2"
	v2, err := store.PublishExpected(ctx, def, "author", "rename", 1)
	if err != nil || v2 != 2 {
		t.Fatalf("publish v2: %d %v", v2, err)
	}
	if _, err := store.PublishExpected(ctx, def, "author", "stale", 1); err == nil {
		t.Fatal("stale publish accepted")
	}
	active, version, err := store.Active(ctx, "approval-flow")
	if err != nil || version != 2 || active.Name != "Approval Flow v2" {
		t.Fatalf("active: %d %v", version, err)
	}
	if err := store.Rollback(ctx, "approval-flow", 1); err != nil {
		t.Fatal(err)
	}
	active, version, err = store.Active(ctx, "approval-flow")
	if err != nil || version != 1 || active.Name != "Approval Flow" {
		t.Fatalf("rollback: %d %v", version, err)
	}
	history, err := store.History(ctx, "approval-flow")
	if err != nil || len(history) != 2 || history[0].Version != 2 {
		t.Fatalf("history: %v %#v", err, history)
	}

	runs := workflow.NewDBStore()
	engine := workflow.NewEngine(workflow.BuiltinRegistry(), runs)
	engine.DefinitionResolver = store.GetDefinition
	sent := 0
	engine.RegisterHandler("send_email", func(context.Context, workflow.HandlerRequest) (workflow.HandlerResult, error) {
		sent++
		return workflow.HandlerResult{Output: map[string]any{"sent": true}}, nil
	})
	res, err := engine.Run(ctx, active, map[string]any{"customer": "A"}, workflow.RunOptions{IdempotencyKey: "idem-1"})
	if err != nil || res.Status != workflow.StatusWaitingApproval || res.ApprovalID == "" {
		t.Fatalf("run waiting: %v %#v", err, res)
	}
	// A fresh engine instance simulates process restart and loads only from DB.
	restarted := workflow.NewEngine(workflow.BuiltinRegistry(), runs)
	restarted.DefinitionResolver = store.GetDefinition
	restarted.RegisterHandler("send_email", func(context.Context, workflow.HandlerRequest) (workflow.HandlerResult, error) {
		sent++
		return workflow.HandlerResult{Output: map[string]any{"sent": true}}, nil
	})
	res, err = restarted.Resume(ctx, res.RunID, "approved", "operator")
	if err != nil || res.Status != workflow.StatusCompleted || sent != 1 {
		t.Fatalf("restart resume: %v %#v sent=%d", err, res, sent)
	}
	again, err := restarted.Run(ctx, active, map[string]any{"customer": "A"}, workflow.RunOptions{IdempotencyKey: "idem-1"})
	if err != nil || again.RunID != res.RunID || sent != 1 {
		t.Fatalf("durable idempotency: %v %#v sent=%d", err, again, sent)
	}
	cp, err := runs.LatestCheckpoint(ctx, res.RunID)
	if err != nil || cp.Sequence < 3 || cp.Status != workflow.StatusCompleted {
		t.Fatalf("checkpoint: %#v %v", cp, err)
	}
	pending, err := store.PendingApprovals(ctx, 10)
	if err != nil || len(pending) != 0 {
		t.Fatalf("pending approvals: %v %#v", err, pending)
	}
}
