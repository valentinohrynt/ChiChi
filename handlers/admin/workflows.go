package admin

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"app/services"
	"app/services/agent"
	"app/services/operators"
	"app/services/workflow"
	"app/services/workflowapp"

	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

func workflowEnabled(r *web.Request) bool {
	return services.From(r).Features.WorkflowStudioEnabled
}

func workflowDurableEnabled(r *web.Request) bool {
	return workflowEnabled(r) && services.From(r).Features.WorkflowDurableEnabled
}

func WorkflowStudio(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	if !workflowEnabled(r) {
		return inertia.Render("Workflows", inertia.Props{"role": "admin", "enabled": false, "workflows": []any{}, "templates": []any{}, "approvals": []any{}, "runs": []any{}, "node_types": []any{}, "agents": []any{}})
	}
	defs := workflow.NewDBDefinitionStore()
	runsStore := workflow.NewDBStore()
	workflows, err := defs.List(r, "default")
	if err != nil {
		return web.Abort(503)
	}
	approvals, err := defs.PendingApprovalsForWorkspace(r, "default", 50)
	if err != nil {
		return web.Abort(503)
	}
	runs, err := runsStore.RecentRuns(r, "default", 25)
	if err != nil {
		return web.Abort(503)
	}
	templates := []map[string]any{}
	for _, t := range workflow.BuiltinTemplates() {
		templates = append(templates, map[string]any{"id": t.ID, "name": t.Name, "description": t.Description, "category": t.Category, "definition": t.Definition})
	}
	studio, _, err := agent.LoadStudio(r)
	if err != nil {
		return web.Abort(503)
	}
	agents := []map[string]string{}
	for _, p := range studio.Agents {
		agents = append(agents, map[string]string{"id": p.ID, "name": p.Name, "description": p.Description})
	}
	nodeTypes := workflow.BuiltinRegistry().List()
	nodeStatus := workflowapp.ExecutionStatusContext(r, workflowEngine(r), workflow.BuiltinRegistry())
	return inertia.Render("Workflows", inertia.Props{
		"role": "admin", "enabled": true, "workflows": workflows, "templates": templates, "approvals": approvals,
		"runs": runs, "node_types": nodeTypes, "node_status": nodeStatus, "result": r.URL.Query().Get("result"),
		"durable_enabled": workflowDurableEnabled(r), "agents": agents,
	})
}

func WorkflowDetail(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	if !workflowEnabled(r) {
		return web.Abort(404)
	}
	id := r.URL.Query().Get("id")
	store := workflow.NewDBDefinitionStore()
	def, version, err := store.Active(r, id)
	if err != nil {
		return web.JSON(map[string]string{"error": "Workflow not found."}).WithStatus(404)
	}
	if def.Workspace != "" && def.Workspace != "default" {
		return web.JSON(map[string]string{"error": "Workflow not found."}).WithStatus(404)
	}
	history, err := store.History(r, id)
	if err != nil {
		return web.Abort(503)
	}
	return web.JSON(map[string]any{"definition": def, "active_version": version, "history": history})
}

func WorkflowSave(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	if !workflowEnabled(r) {
		return web.Abort(404)
	}
	var f struct {
		Action    string `json:"action"`
		ID        string `json:"id"`
		Snapshot  string `json:"snapshot"`
		Changelog string `json:"changelog"`
		Expected  int    `json:"expected,omitempty"`
		Target    int    `json:"target,omitempty"`
		RunID     string `json:"run_id,omitempty"`
	}
	if r.BindInto(&f) != nil || len(f.Snapshot) > 4*1024*1024 {
		return web.Abort(422)
	}
	store := workflow.NewDBDefinitionStore()
	author := operators.Username(r)
	if author == "" {
		author = "admin"
	}
	switch f.Action {
	case "publish":
		var def workflow.Definition
		if err := json.Unmarshal([]byte(f.Snapshot), &def); err != nil {
			return web.Text("Invalid workflow JSON.").WithStatus(422)
		}
		if def.Workspace == "" {
			def.Workspace = "default"
		}
		if def.Workspace != "default" {
			return web.Text("Cross-workspace workflow write denied.").WithStatus(403)
		}
		if f.ID != "" && def.ID != f.ID {
			return web.Text("Workflow ID mismatch.").WithStatus(422)
		}
		if err := workflowapp.ValidateExecutableContext(r, def, workflowEngine(r), workflow.BuiltinRegistry()); err != nil {
			return web.Text(err.Error()).WithStatus(422)
		}
		var version int
		var err error
		if f.Expected > 0 {
			version, err = store.PublishExpected(r, def, author, strings.TrimSpace(f.Changelog), f.Expected)
		} else {
			version, err = store.Publish(r, def, author, strings.TrimSpace(f.Changelog))
		}
		if err != nil {
			return web.Text(err.Error()).WithStatus(422)
		}
		if err := recordAudit(r, "workflow.publish", "workflow", def.ID, "success", map[string]any{"version": version, "changelog": f.Changelog}); err != nil {
			return web.Text("Workflow published but audit logging failed.").WithStatus(503)
		}
		return web.Redirect("/admin/workflows?id=" + def.ID + "&result=published_v" + strconv.Itoa(version))
	case "rollback":
		if f.Target < 1 {
			return web.Abort(422)
		}
		if target, err := store.GetDefinition(r, f.ID, f.Target); err != nil || (target.Workspace != "" && target.Workspace != "default") {
			return web.Text("Workflow not found.").WithStatus(404)
		}
		if err := store.Rollback(r, f.ID, f.Target); err != nil {
			return web.Text(err.Error()).WithStatus(422)
		}
		if err := recordAudit(r, "workflow.rollback", "workflow", f.ID, "success", map[string]any{"target_version": f.Target}); err != nil {
			return web.Text("Workflow rolled back but audit logging failed.").WithStatus(503)
		}
		return web.Redirect("/admin/workflows?id=" + f.ID + "&result=rolled_back")
	case "import":
		defs, err := workflow.Import([]byte(f.Snapshot), workflow.BuiltinRegistry())
		if err != nil {
			return web.Text(err.Error()).WithStatus(422)
		}
		for i := range defs {
			if defs[i].Workspace == "" {
				defs[i].Workspace = "default"
			}
			if defs[i].Workspace != "default" {
				return web.Text("Cross-workspace workflow import denied.").WithStatus(403)
			}
			if err := workflowapp.ValidateExecutableContext(r, defs[i], workflowEngine(r), workflow.BuiltinRegistry()); err != nil {
				return web.Text(err.Error()).WithStatus(422)
			}
		}
		published := []string{}
		for _, def := range defs {
			version, err := store.Publish(r, def, author, "imported bundle")
			if err != nil {
				return web.Text(fmt.Sprintf("Import stopped at %s: %v", def.ID, err)).WithStatus(422)
			}
			published = append(published, fmt.Sprintf("%s@%d", def.ID, version))
		}
		if err := recordAudit(r, "workflow.import", "workflow_bundle", "import", "success", map[string]any{"published": published}); err != nil {
			return web.Text("Workflows imported but audit logging failed.").WithStatus(503)
		}
		return web.Redirect("/admin/workflows?result=imported_" + strconv.Itoa(len(published)))
	case "cancel":
		if !workflowDurableEnabled(r) {
			return web.Text("Workflow durable execution is disabled.").WithStatus(404)
		}
		if f.RunID == "" {
			return web.Abort(422)
		}
		if run, err := workflow.NewDBStore().GetRun(r, f.RunID); err != nil || (run.Workspace != "" && run.Workspace != "default") {
			return web.Text("Run not found.").WithStatus(404)
		}
		engine := workflowEngine(r)
		if err := engine.Cancel(r, f.RunID); err != nil {
			return web.Text("Run cancellation failed.").WithStatus(422)
		}
		if err := recordAudit(r, "workflow.cancel", "workflow_run", f.RunID, "success", nil); err != nil {
			return web.Text("Run cancelled but audit logging failed.").WithStatus(503)
		}
		return web.Redirect("/admin/workflows?result=cancelled")
	default:
		return web.Abort(422)
	}
}

func workflowEngine(r *web.Request) *workflow.Engine {
	store := workflow.NewDBDefinitionStore()
	engine := workflow.NewEngine(workflow.BuiltinRegistry(), workflow.NewDBStore())
	engine.DefinitionResolver = store.GetDefinition
	workflowapp.Register(engine)
	engine.Observer = workflowapp.ObserveSpan
	return engine
}

func WorkflowRun(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	if !workflowEnabled(r) {
		return web.Abort(404)
	}
	if !workflowDurableEnabled(r) {
		return web.JSON(map[string]string{"error": "Workflow durable execution is disabled."}).WithStatus(404)
	}
	var f struct {
		ID             string `json:"id"`
		Version        int    `json:"version,omitempty"`
		Input          string `json:"input"`
		IdempotencyKey string `json:"idempotency_key,omitempty"`
		DryRun         bool   `json:"dry_run,omitempty"`
	}
	if r.BindInto(&f) != nil || len(f.Input) > 64*1024 || len(f.IdempotencyKey) > 128 {
		return web.Abort(422)
	}
	input := map[string]any{}
	if strings.TrimSpace(f.Input) != "" {
		if err := json.Unmarshal([]byte(f.Input), &input); err != nil || input == nil {
			return web.JSON(map[string]string{"error": "Input must be a JSON object."}).WithStatus(422)
		}
	}
	store := workflow.NewDBDefinitionStore()
	var def workflow.Definition
	var err error
	if f.Version > 0 {
		def, err = store.GetDefinition(r, f.ID, f.Version)
	} else {
		def, _, err = store.Active(r, f.ID)
	}
	if err != nil {
		return web.JSON(map[string]string{"error": "Workflow not found."}).WithStatus(404)
	}
	if def.Workspace != "" && def.Workspace != "default" {
		return web.JSON(map[string]string{"error": "Workflow not found."}).WithStatus(404)
	}
	engine := workflowEngine(r)
	result, runErr := engine.Run(r, def, input, workflow.RunOptions{IdempotencyKey: strings.TrimSpace(f.IdempotencyKey), DryRun: f.DryRun})
	if runErr != nil {
		return web.JSON(map[string]any{"error": runErr.Error()}).WithStatus(422)
	}
	return web.JSON(map[string]any{"run": result})
}

func WorkflowDebug(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	if !workflowEnabled(r) {
		return web.Abort(404)
	}
	if !workflowDurableEnabled(r) {
		return web.JSON(map[string]string{"error": "Workflow durable execution is disabled."}).WithStatus(404)
	}
	runID := r.URL.Query().Get("id")
	store := workflow.NewDBStore()
	run, err := store.GetRun(r, runID)
	if err != nil {
		return web.JSON(map[string]string{"error": "Run not found."}).WithStatus(404)
	}
	if run.Workspace != "" && run.Workspace != "default" {
		return web.JSON(map[string]string{"error": "Run not found."}).WithStatus(404)
	}
	events, err := store.ListEvents(r, runID)
	if err != nil {
		return web.Abort(503)
	}
	checkpoint, _ := store.LatestCheckpoint(r, runID)
	redactedEvents := make([]workflow.Event, len(events))
	for i, event := range events {
		redactedEvents[i] = event
		redactedEvents[i].Data = redactDebugMap(event.Data)
	}
	return web.JSON(map[string]any{
		"run": map[string]any{"id": run.ID, "workflow_id": run.WorkflowID, "workflow_version": run.WorkflowVersion, "status": run.Status,
			"error": run.Error, "waiting_node": run.WaitingNode, "approval_id": run.ApprovalID, "started_at": run.StartedAt,
			"updated_at": run.UpdatedAt, "step_count": run.State.Steps, "node_state": run.State.NodeState},
		"events": redactedEvents, "checkpoint": map[string]any{"sequence": checkpoint.Sequence, "node_id": checkpoint.NodeID, "status": checkpoint.Status, "created_at": checkpoint.CreatedAt},
	})
}

func redactDebugMap(data map[string]any) map[string]any {
	if data == nil {
		return nil
	}
	out := map[string]any{}
	for key, value := range data {
		lower := strings.ToLower(key)
		if strings.Contains(lower, "secret") || strings.Contains(lower, "password") || strings.Contains(lower, "token") ||
			strings.Contains(lower, "email") || strings.Contains(lower, "phone") || strings.Contains(lower, "address") ||
			strings.Contains(lower, "attachment") || lower == "input" || lower == "output" {
			if lower == "input" || lower == "output" {
				out[key] = "[redacted by default]"
			} else {
				out[key] = "[redacted]"
			}
			continue
		}
		out[key] = redactDebugValue(value)
	}
	return out
}

func redactDebugValue(value any) any {
	switch v := value.(type) {
	case map[string]any:
		return redactDebugMap(v)
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = redactDebugValue(item)
		}
		return out
	default:
		return value
	}
}

func WorkflowApproval(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	if !workflowEnabled(r) {
		return web.Abort(404)
	}
	if !workflowDurableEnabled(r) {
		return web.Text("Workflow durable execution is disabled.").WithStatus(404)
	}
	var f struct {
		Action       string `json:"action"`
		ApprovalID   string `json:"approval_id"`
		RunID        string `json:"run_id"`
		Confirmation string `json:"confirmation"`
	}
	if r.BindInto(&f) != nil {
		return web.Abort(422)
	}
	decision := ""
	switch f.Action {
	case "approve":
		if f.Confirmation != "APPROVE" {
			return web.Abort(422)
		}
		decision = "approved"
	case "reject":
		if f.Confirmation != "REJECT" {
			return web.Abort(422)
		}
		decision = "rejected"
	default:
		return web.Abort(422)
	}
	runs := workflow.NewDBStore()
	run, err := runs.GetRun(r, f.RunID)
	if err != nil || (run.Workspace != "" && run.Workspace != "default") || run.ApprovalID != f.ApprovalID || run.Status != workflow.StatusWaitingApproval {
		return web.Text("Approval not available or already resolved.").WithStatus(409)
	}
	engine := workflowEngine(r)
	actor := operators.Username(r)
	if actor == "" {
		actor = "admin"
	}
	if _, err := engine.Resume(r, f.RunID, decision, actor); err != nil {
		return web.Text(err.Error()).WithStatus(409)
	}
	if err := recordAudit(r, "workflow.approval", "workflow_run", f.RunID, "success", map[string]any{"approval_id": f.ApprovalID, "decision": decision}); err != nil {
		return web.Text("Approval resolved but audit logging failed.").WithStatus(503)
	}
	return web.Redirect("/admin/workflows?result=approval_" + decision)
}

func WorkflowExport(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	if !workflowEnabled(r) {
		return web.Abort(404)
	}
	store := workflow.NewDBDefinitionStore()
	id := r.URL.Query().Get("id")
	defs := []workflow.Definition{}
	if id != "" {
		def, _, err := store.Active(r, id)
		if err != nil {
			return web.Abort(404)
		}
		if def.Workspace != "" && def.Workspace != "default" {
			return web.Abort(404)
		}
		defs = append(defs, def)
	} else {
		summaries, err := store.List(r, "default")
		if err != nil {
			return web.Abort(503)
		}
		for _, summary := range summaries {
			if len(defs) >= 64 {
				break
			}
			if def, _, err := store.Active(r, summary.ID); err == nil {
				defs = append(defs, def)
			}
		}
	}
	raw, err := workflow.Export(defs)
	if err != nil {
		return web.Text(err.Error()).WithStatus(422)
	}
	return web.Text(string(raw)).
		WithHeader("Content-Type", "application/json; charset=utf-8").
		WithHeader("Content-Disposition", `attachment; filename="chichi-workflows.json"`)
}

// WorkflowNow is a test seam for deterministic timestamps.
var WorkflowNow = func() time.Time { return time.Now().UTC() }
