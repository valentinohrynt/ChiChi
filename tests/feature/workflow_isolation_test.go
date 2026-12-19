package feature_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"app/services/workflow"
	"app/tests"

	"go.laravel.com/laraveltest"
)

func TestWorkflowAdminWorkspaceIsolation(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"CHICHI_ADMIN_USERNAME": "admin", "CHICHI_ADMIN_PASSWORD": "0123456789abcdef",
		"CHICHI_WORKFLOW_STUDIO_ENABLED": "true", "CHICHI_WORKFLOW_DURABLE_ENABLED": "true",
	}))
	ctx := client.Context()
	foreign := workflow.Definition{
		SchemaVersion: workflow.SchemaVersion, ID: "wf-foreign-workspace", Workspace: "other", Name: "Foreign",
		Trigger: workflow.Trigger{Type: "incoming_message"},
		Nodes: []workflow.Node{
			{ID: "start", Type: "incoming_message"},
			{ID: "approve", Type: "human_approval", Config: map[string]any{"prompt": "Approve foreign?"}},
			{ID: "end", Type: "end"},
		},
		Edges: []workflow.Edge{
			{From: "start", To: "approve"}, {From: "approve", FromPort: "approved", To: "end"},
		},
		Limits: workflow.Limits{MaxSteps: 10, MaxParallel: 1, MaxDurationMS: 5000},
	}
	store := workflow.NewDBDefinitionStore()
	if _, err := store.Publish(ctx, foreign, "author", "foreign"); err != nil {
		t.Fatal(err)
	}
	auth := client.WithHeader("Authorization", adminBasic("admin", "0123456789abcdef"))
	res := auth.PostJSON("/admin/workflows/run", map[string]any{"id": foreign.ID, "version": 1, "input": "{}"})
	res.AssertStatus(404)

	crossSnapshot, _ := json.Marshal(workflow.Definition{
		SchemaVersion: workflow.SchemaVersion, ID: "wf-cross-write", Workspace: "other", Name: "Cross",
		Trigger: workflow.Trigger{Type: "incoming_message"},
		Nodes:   []workflow.Node{{ID: "start", Type: "incoming_message"}, {ID: "end", Type: "end"}},
		Edges:   []workflow.Edge{{From: "start", To: "end"}},
		Limits:  workflow.Limits{MaxSteps: 10, MaxParallel: 1, MaxDurationMS: 5000},
	})
	auth.PostJSON("/admin/workflows", map[string]any{"action": "publish", "id": "wf-cross-write", "snapshot": string(crossSnapshot)}).AssertStatus(403)

	engine := workflow.NewEngine(workflow.BuiltinRegistry(), workflow.NewDBStore())
	engine.DefinitionResolver = func(context.Context, string, int) (workflow.Definition, error) {
		return foreign, nil
	}
	run, err := engine.Run(ctx, foreign, map[string]any{}, workflow.RunOptions{IdempotencyKey: "foreign-approval-run"})
	if err != nil || run.Status != workflow.StatusWaitingApproval || run.ApprovalID == "" {
		t.Fatalf("foreign run creation: %v %#v", err, run)
	}
	debug := auth.Get("/admin/workflows/run?id=" + run.RunID)
	debug.AssertStatus(404)
	auth.PostJSON("/admin/workflows/approvals", map[string]any{
		"action": "approve", "approval_id": run.ApprovalID, "run_id": run.RunID, "confirmation": "APPROVE",
	}).AssertStatus(409)
	approvals, err := store.PendingApprovalsForWorkspace(ctx, "default", 10)
	if err != nil || len(approvals) != 0 {
		t.Fatalf("default workspace listed foreign approvals: %v %#v", err, approvals)
	}
	// The foreign run remains untouched and still waiting for its own workspace.
	stillWaiting, err := workflow.NewDBStore().GetRun(ctx, run.RunID)
	if err != nil || stillWaiting.Status != workflow.StatusWaitingApproval {
		t.Fatalf("foreign run changed by default workspace: %v %#v", err, stillWaiting)
	}
	if strings.TrimSpace(stillWaiting.Workspace) != "other" {
		t.Fatalf("foreign run workspace changed: %q", stillWaiting.Workspace)
	}
}
