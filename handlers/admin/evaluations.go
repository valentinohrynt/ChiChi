package admin

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"app/services"
	"app/services/agent"
	"app/services/evaluation"
	"app/services/operators"

	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

func evaluationEnabled(r *web.Request) bool {
	return services.From(r).Features.EvaluationEnabled
}

func EvaluationsIndex(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	if !evaluationEnabled(r) {
		return inertia.Render("Evaluations", inertia.Props{"role": "admin", "enabled": false})
	}
	datasets, err := evaluation.ListDatasets(r, "default")
	if err != nil {
		return web.Abort(503)
	}
	runs, err := evaluation.ListRuns(r, "default", "")
	if err != nil {
		return web.Abort(503)
	}
	reviews, err := evaluation.ListReviews(r, "default", 100)
	if err != nil {
		return web.Abort(503)
	}
	studio, _, err := agent.LoadStudio(r)
	if err != nil {
		return web.Abort(503)
	}
	agents := []map[string]string{}
	for _, profile := range studio.Agents {
		agents = append(agents, map[string]string{"id": profile.ID, "name": profile.Name})
	}
	runSummaries := []map[string]any{}
	for _, report := range runs {
		runSummaries = append(runSummaries, map[string]any{
			"run_id": report.RunID, "dataset_id": report.DatasetID, "subject_id": report.SubjectID,
			"subject_type": report.SubjectType, "passed": report.Passed, "pass_rate": report.PassRate,
			"average_score": report.AverageScore, "case_count": report.CaseCount, "completed_at": report.CompletedAt,
		})
	}
	return inertia.Render("Evaluations", inertia.Props{
		"role": "admin", "enabled": true, "datasets": datasets, "runs": runSummaries, "reviews": reviews,
		"agents": agents, "result": r.URL.Query().Get("result"),
	})
}

func EvaluationSave(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	if !evaluationEnabled(r) {
		return web.Abort(404)
	}
	var f struct {
		Action   string `json:"action"`
		Snapshot string `json:"snapshot"`
		Revision string `json:"revision"`
	}
	if r.BindInto(&f) != nil || len(f.Snapshot) > 2*1024*1024 {
		return web.Abort(422)
	}
	switch f.Action {
	case "seed":
		existing, err := evaluation.ListDatasets(r, "default")
		if err != nil {
			return web.Text("Unable to load evaluation datasets.").WithStatus(503)
		}
		have := map[string]bool{}
		for _, ds := range existing {
			have[ds.ID] = true
		}
		created := 0
		for _, ds := range evaluation.BuiltinDatasets("default") {
			if have[ds.ID] {
				continue
			}
			if _, err := evaluation.SaveDataset(r, ds, ""); err != nil {
				return web.Text(err.Error()).WithStatus(422)
			}
			created++
		}
		if err := recordAudit(r, "evaluation.seed", "evaluation_dataset", "builtin", "success", map[string]any{"created": created}); err != nil {
			return web.Text("Datasets seeded but audit logging failed.").WithStatus(503)
		}
		return web.Redirect("/admin/evaluations?result=seeded_" + strconv.Itoa(created))
	case "save":
		var dataset evaluation.Dataset
		if err := json.Unmarshal([]byte(f.Snapshot), &dataset); err != nil {
			return web.Text("Invalid evaluation dataset JSON.").WithStatus(422)
		}
		if dataset.Workspace == "" {
			dataset.Workspace = "default"
		}
		if dataset.Workspace != "default" {
			return web.Text("Cross-workspace dataset write denied.").WithStatus(403)
		}
		if _, err := evaluation.SaveDataset(r, dataset, f.Revision); err != nil {
			return web.Text(err.Error()).WithStatus(422)
		}
		if err := recordAudit(r, "evaluation.dataset.save", "evaluation_dataset", dataset.ID, "success", map[string]any{"cases": len(dataset.Cases)}); err != nil {
			return web.Text("Dataset saved but audit logging failed.").WithStatus(503)
		}
		return web.Redirect("/admin/evaluations?result=dataset_saved")
	default:
		return web.Abort(422)
	}
}

func EvaluationRun(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	if !evaluationEnabled(r) {
		return web.Abort(404)
	}
	var f struct {
		DatasetID    string `json:"dataset_id"`
		AgentID      string `json:"agent_id"`
		Confirmation string `json:"confirmation"`
	}
	if r.BindInto(&f) != nil || f.Confirmation != "RUN" || f.DatasetID == "" || f.AgentID == "" {
		return web.JSON(map[string]string{"error": "Dataset, agent and explicit RUN confirmation are required."}).WithStatus(422)
	}
	dataset, err := evaluation.GetDataset(r, "default", f.DatasetID)
	if err != nil {
		return web.JSON(map[string]string{"error": "Evaluation dataset not found."}).WithStatus(404)
	}
	studio, studioRev, err := agent.LoadStudio(r)
	if err != nil {
		return web.JSON(map[string]string{"error": "Agent Studio unavailable."}).WithStatus(503)
	}
	profile, ok := studio.Find(f.AgentID)
	if !ok {
		return web.JSON(map[string]string{"error": "Agent profile not found."}).WithStatus(422)
	}
	ai, _, err := services.AIConfig(r)
	if err != nil {
		return web.JSON(map[string]string{"error": "AI configuration unavailable."}).WithStatus(503)
	}
	subject := evaluation.SubjectFunc{
		SubjectID: f.AgentID,
		Run: func(ctx context.Context, c evaluation.Case) (evaluation.Actual, error) {
			started := time.Now()
			tools := []string{}
			answer, runErr := agent.Run(ctx, ai, c.Input, nil, "", agent.RunOptions{
				Studio:    &agent.StudioRuntime{Config: studio, Current: profile},
				Workspace: "default", AgentRevision: studioRev, ReadOnly: true,
				Trace: func(step agent.TraceStep) {
					if step.Tool != "provider_error" && step.Tool != "review_intent" && step.Tool != "review_response" && step.Tool != "review_grounded_response" {
						tools = append(tools, step.Tool)
					}
				},
			})
			actual := evaluation.Actual{Output: answer, Tools: tools, LatencyMS: time.Since(started).Milliseconds()}
			if runErr != nil {
				actual.Error = runErr.Error()
			}
			return actual, nil
		},
	}
	report, err := evaluation.Run(r, dataset, subject)
	if err != nil {
		return web.JSON(map[string]string{"error": err.Error()}).WithStatus(422)
	}
	report.SubjectType = "agent"
	if err := evaluation.SaveRun(r, "default", report); err != nil && !strings.Contains(err.Error(), "duplicate") {
		return web.JSON(map[string]string{"error": "Evaluation ran but result persistence failed."}).WithStatus(503)
	}
	if err := recordAudit(r, "evaluation.run", "evaluation_dataset", dataset.ID, "success", map[string]any{"agent_id": f.AgentID, "run_id": report.RunID, "pass_rate": report.PassRate}); err != nil {
		return web.JSON(map[string]any{"report": report, "warning": "audit logging failed"}).WithStatus(200)
	}
	return web.JSON(map[string]any{"report": report})
}

func EvaluationReview(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" && operators.Role(r) != "support" {
		return web.Abort(403)
	}
	if !evaluationEnabled(r) {
		return web.Abort(404)
	}
	var f struct {
		Scope               string   `json:"scope"`
		MessageID           int64    `json:"message_id"`
		Rating              int      `json:"rating"`
		Categories          []string `json:"categories"`
		IncorrectTool       bool     `json:"incorrect_tool"`
		MissingContext      bool     `json:"missing_context"`
		Hallucination       bool     `json:"hallucination"`
		SuggestedCorrection string   `json:"suggested_correction"`
	}
	if r.BindInto(&f) != nil {
		return web.Abort(422)
	}
	actor := operators.Username(r)
	if actor == "" {
		actor = operators.Role(r)
	}
	review := evaluation.QualityReview{
		Workspace: "default", Scope: strings.TrimSpace(f.Scope), Operator: actor, Rating: f.Rating,
		Categories: f.Categories, IncorrectTool: f.IncorrectTool, MissingContext: f.MissingContext,
		Hallucination: f.Hallucination, SuggestedCorrection: strings.TrimSpace(f.SuggestedCorrection),
	}
	if f.MessageID > 0 {
		if !operators.CanMessage(r, f.MessageID) {
			return web.Abort(404)
		}
		review.MessageID = &f.MessageID
	}
	if err := evaluation.RecordReview(r, review); err != nil {
		return web.Text(err.Error()).WithStatus(422)
	}
	if err := recordAudit(r, "evaluation.review", "conversation_quality", review.Scope, "success", map[string]any{"rating": review.Rating, "message_id": f.MessageID}); err != nil {
		return web.Text("Review recorded but audit logging failed.").WithStatus(503)
	}
	return web.Redirect("/admin/evaluations?result=review_recorded")
}
