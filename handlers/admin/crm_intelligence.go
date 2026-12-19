package admin

import (
	"encoding/json"
	"strings"

	"app/services"
	"app/services/crm"
	"app/services/operators"

	"go.laravel.com/web"
)

func advancedCRMEnabled(r *web.Request) bool {
	return services.From(r).Features.AdvancedCRMEnabled
}

func CRMAdvancedIndex(r *web.Request) *web.Response {
	role := operators.Role(r)
	if role != "admin" && role != "support" && role != "viewer" {
		return web.Abort(403)
	}
	if !advancedCRMEnabled(r) {
		return web.JSON(map[string]string{"error": "Advanced CRM is disabled."}).WithStatus(404)
	}
	scope := strings.TrimSpace(r.URL.Query().Get("scope"))
	if !crm.ValidScope(scope) || !operators.CanScope(r, scope) {
		return web.Abort(403)
	}
	values, err := crm.GetFieldValues(r, "default", scope)
	if err != nil {
		return web.JSON(map[string]string{"error": "CRM field values unavailable."}).WithStatus(503)
	}
	latest, _ := crm.LatestLeadScore(r, "default", scope)
	history, err := crm.LeadScoreHistory(r, "default", scope)
	if err != nil {
		return web.JSON(map[string]string{"error": "Lead score history unavailable."}).WithStatus(503)
	}
	if len(history) > 20 {
		history = history[:20]
	}
	summary, stale, err := crm.GetConversationSummary(r, "default", scope)
	if err != nil {
		return web.JSON(map[string]string{"error": "Conversation summary unavailable."}).WithStatus(503)
	}
	preferences, err := crm.ListPreferences(r, "default", scope)
	if err != nil {
		return web.JSON(map[string]string{"error": "Customer preferences unavailable."}).WithStatus(503)
	}
	timeline, err := crm.CustomerTimeline(r, "default", scope)
	if err != nil {
		return web.JSON(map[string]string{"error": "Customer timeline unavailable."}).WithStatus(503)
	}
	fields, err := crm.ListFieldDefinitions(r, "default")
	if err != nil {
		return web.JSON(map[string]string{"error": "CRM field definitions unavailable."}).WithStatus(503)
	}
	rules, err := crm.ListScoringRules(r, "default")
	if err != nil {
		return web.JSON(map[string]string{"error": "Lead scoring rules unavailable."}).WithStatus(503)
	}
	segments, err := crm.ListSegments(r, "default")
	if err != nil {
		return web.JSON(map[string]string{"error": "Customer segments unavailable."}).WithStatus(503)
	}
	pipelines, err := crm.ListPipelines(r, "default")
	if err != nil {
		return web.JSON(map[string]string{"error": "CRM pipelines unavailable."}).WithStatus(503)
	}
	return web.JSON(map[string]any{
		"scope": scope, "role": role, "field_definitions": fields, "field_values": values,
		"scoring_rules": rules, "latest_score": latest, "score_history": history,
		"segments": segments, "pipelines": pipelines, "summary": summary, "summary_stale": stale,
		"preferences": preferences, "timeline": timeline,
		"copilot_enabled": services.From(r).Features.AICopilotEnabled,
	})
}

type crmAdvancedRequest struct {
	Action           string `json:"action"`
	Scope            string `json:"scope"`
	ID               string `json:"id"`
	Revision         string `json:"revision"`
	Name             string `json:"name"`
	FieldType        string `json:"field_type"`
	Options          string `json:"options"`
	Required         bool   `json:"required"`
	FieldID          string `json:"field_id"`
	Value            any    `json:"value"`
	Snapshot         string `json:"snapshot"`
	PipelineID       string `json:"pipeline_id"`
	TargetStage      string `json:"target_stage"`
	Score            *int   `json:"score"`
	Reason           string `json:"reason"`
	PreferenceID     string `json:"preference_id"`
	PreferenceName   string `json:"preference_name"`
	PreferenceValue  string `json:"preference_value"`
	Consent          bool   `json:"consent"`
	SourceMessageID  *int64 `json:"source_message_id"`
	Confirmation     string `json:"confirmation"`
}

func CRMAdvancedAction(r *web.Request) *web.Response {
	role := operators.Role(r)
	if role != "admin" && role != "support" {
		return web.Abort(403)
	}
	if !advancedCRMEnabled(r) {
		return web.JSON(map[string]string{"error": "Advanced CRM is disabled."}).WithStatus(404)
	}
	var f crmAdvancedRequest
	if r.BindInto(&f) != nil || len(f.Snapshot) > 32000 {
		return web.JSON(map[string]string{"error": "Invalid request."}).WithStatus(422)
	}
	actor := operators.Username(r)
	contactAction := func() bool {
		if !crm.ValidScope(f.Scope) || !operators.CanScope(r, f.Scope) {
			return false
		}
		return true
	}
	configOnly := func() *web.Response {
		if role != "admin" {
			return web.Abort(403)
		}
		return nil
	}
	audit := func(action, resource, id string, details map[string]any) *web.Response {
		if err := recordAudit(r, action, resource, id, "success", details); err != nil {
			return web.JSON(map[string]string{"error": "CRM action completed but audit logging failed."}).WithStatus(503)
		}
		return nil
	}
	switch f.Action {
	case "field_save":
		if denied := configOnly(); denied != nil {
			return denied
		}
		options := []string{}
		for _, option := range strings.Split(f.Options, ",") {
			if option = strings.TrimSpace(option); option != "" {
				options = append(options, option)
			}
		}
		revision, err := crm.SaveFieldDefinition(r, crm.FieldDefinition{
			ID: f.ID, Workspace: "default", Name: f.Name, Type: crm.FieldType(f.FieldType), Options: options, Required: f.Required,
		}, f.Revision)
		if err != nil {
			return web.JSON(map[string]string{"error": err.Error()}).WithStatus(422)
		}
		if failed := audit("crm.field.save", "crm_field", f.ID, map[string]any{"type": f.FieldType}); failed != nil {
			return failed
		}
		return web.JSON(map[string]any{"id": f.ID, "revision": revision})
	case "field_value":
		if !contactAction() {
			return web.Abort(403)
		}
		revision, err := crm.SetFieldValue(r, "default", f.Scope, f.FieldID, f.Value, f.Revision)
		if err != nil {
			return web.JSON(map[string]string{"error": err.Error()}).WithStatus(422)
		}
		if failed := audit("crm.field_value.save", "contact", f.Scope, map[string]any{"field_id": f.FieldID}); failed != nil {
			return failed
		}
		return web.JSON(map[string]any{"field_id": f.FieldID, "revision": revision})
	case "rule_save":
		if denied := configOnly(); denied != nil {
			return denied
		}
		var rule crm.ScoringRule
		if err := json.Unmarshal([]byte(f.Snapshot), &rule); err != nil {
			return web.JSON(map[string]string{"error": "Invalid scoring rule JSON."}).WithStatus(422)
		}
		if f.ID != "" {
			rule.ID = f.ID
		}
		rule.Workspace = "default"
		revision, err := crm.SaveScoringRule(r, rule, f.Revision)
		if err != nil {
			return web.JSON(map[string]string{"error": err.Error()}).WithStatus(422)
		}
		if failed := audit("crm.scoring_rule.save", "crm_scoring_rule", rule.ID, map[string]any{"enabled": rule.Enabled}); failed != nil {
			return failed
		}
		return web.JSON(map[string]any{"id": rule.ID, "revision": revision})
	case "segment_save":
		if denied := configOnly(); denied != nil {
			return denied
		}
		var segment crm.Segment
		if err := json.Unmarshal([]byte(f.Snapshot), &segment); err != nil {
			return web.JSON(map[string]string{"error": "Invalid segment JSON."}).WithStatus(422)
		}
		if f.ID != "" {
			segment.ID = f.ID
		}
		segment.Workspace = "default"
		revision, err := crm.SaveSegment(r, segment, f.Revision)
		if err != nil {
			return web.JSON(map[string]string{"error": err.Error()}).WithStatus(422)
		}
		if failed := audit("crm.segment.save", "crm_segment", segment.ID, nil); failed != nil {
			return failed
		}
		return web.JSON(map[string]any{"id": segment.ID, "revision": revision})
	case "segment_evaluate":
		segments, err := crm.ListSegments(r, "default")
		if err != nil {
			return web.JSON(map[string]string{"error": "Segments unavailable."}).WithStatus(503)
		}
		for _, segment := range segments {
			if segment.ID != f.ID {
				continue
			}
			matches, err := crm.EvaluateSegment(r, "default", segment, 100)
			if err != nil {
				return web.JSON(map[string]string{"error": err.Error()}).WithStatus(422)
			}
			return web.JSON(map[string]any{"id": segment.ID, "matches": matches, "count": len(matches)})
		}
		return web.JSON(map[string]string{"error": "Segment not found."}).WithStatus(404)
	case "pipeline_save":
		if denied := configOnly(); denied != nil {
			return denied
		}
		var pipeline crm.PipelineDefinition
		if err := json.Unmarshal([]byte(f.Snapshot), &pipeline); err != nil {
			return web.JSON(map[string]string{"error": "Invalid pipeline JSON."}).WithStatus(422)
		}
		if f.ID != "" {
			pipeline.ID = f.ID
		}
		pipeline.Workspace = "default"
		revision, err := crm.SavePipeline(r, pipeline, f.Revision)
		if err != nil {
			return web.JSON(map[string]string{"error": err.Error()}).WithStatus(422)
		}
		if failed := audit("crm.pipeline.save", "crm_pipeline", pipeline.ID, map[string]any{"stages": len(pipeline.Stages)}); failed != nil {
			return failed
		}
		return web.JSON(map[string]any{"id": pipeline.ID, "revision": revision})
	case "score_recalculate":
		if !contactAction() {
			return web.Abort(403)
		}
		result, err := crm.RecalculateLeadScore(r, "default", f.Scope, actor)
		if err != nil {
			return web.JSON(map[string]string{"error": err.Error()}).WithStatus(422)
		}
		if failed := audit("crm.lead_score.recalculate", "contact", f.Scope, map[string]any{"score": result.Score}); failed != nil {
			return failed
		}
		return web.JSON(map[string]any{"score": result.Score, "contributions": result.Contributions, "evaluated_at": result.EvaluatedAt})
	case "score_override":
		if !contactAction() {
			return web.Abort(403)
		}
		if f.Confirmation != "OVERRIDE" || f.Score == nil || *f.Score < 0 || *f.Score > 100 || strings.TrimSpace(f.Reason) == "" || len(f.Reason) > 500 {
			return web.JSON(map[string]string{"error": "Explicit OVERRIDE confirmation, score 0-100 and reason are required."}).WithStatus(422)
		}
		if err := crm.OverrideLeadScore(r, "default", f.Scope, *f.Score, actor, f.Reason); err != nil {
			return web.JSON(map[string]string{"error": err.Error()}).WithStatus(422)
		}
		if failed := audit("crm.lead_score.override", "contact", f.Scope, map[string]any{"score": *f.Score}); failed != nil {
			return failed
		}
		return web.JSON(map[string]any{"score": *f.Score, "overridden": true})
	case "transition":
		if !contactAction() {
			return web.Abort(403)
		}
		if err := crm.TransitionContactStage(r, "default", f.Scope, f.PipelineID, f.TargetStage, actor); err != nil {
			return web.JSON(map[string]string{"error": err.Error()}).WithStatus(422)
		}
		if failed := audit("crm.stage.transition", "contact", f.Scope, map[string]any{"pipeline_id": f.PipelineID, "target_stage": f.TargetStage}); failed != nil {
			return failed
		}
		return web.JSON(map[string]any{"scope": f.Scope, "stage": f.TargetStage})
	case "summary_refresh":
		if !contactAction() {
			return web.Abort(403)
		}
		summary, err := crm.RefreshConversationSummary(r, "default", f.Scope, "operator")
		if err != nil {
			return web.JSON(map[string]string{"error": err.Error()}).WithStatus(422)
		}
		return web.JSON(map[string]any{"summary": summary, "summary_stale": false})
	case "preference_save":
		if !contactAction() {
			return web.Abort(403)
		}
		pref, err := crm.SavePreference(r, crm.CustomerPreference{
			ID: f.PreferenceID, Workspace: "default", Scope: f.Scope, Name: f.PreferenceName,
			Value: f.PreferenceValue, Consent: f.Consent, SourceMessageID: f.SourceMessageID, UpdatedBy: actor,
		})
		if err != nil {
			return web.JSON(map[string]string{"error": err.Error()}).WithStatus(422)
		}
		if failed := audit("crm.preference.save", "contact", f.Scope, map[string]any{"preference_id": pref.ID, "consent": pref.Consent}); failed != nil {
			return failed
		}
		return web.JSON(map[string]any{"preference": pref})
	case "preference_delete":
		if !contactAction() {
			return web.Abort(403)
		}
		if err := crm.DeletePreference(r, "default", f.Scope, f.PreferenceID); err != nil {
			return web.JSON(map[string]string{"error": err.Error()}).WithStatus(422)
		}
		if failed := audit("crm.preference.delete", "contact", f.Scope, map[string]any{"preference_id": f.PreferenceID}); failed != nil {
			return failed
		}
		return web.JSON(map[string]any{"deleted": true})
	default:
		return web.JSON(map[string]string{"error": "Unsupported CRM action."}).WithStatus(422)
	}
}

func CRMCopilot(r *web.Request) *web.Response {
	role := operators.Role(r)
	if role != "admin" && role != "support" {
		return web.Abort(403)
	}
	if !advancedCRMEnabled(r) || !services.From(r).Features.AICopilotEnabled {
		return web.JSON(map[string]string{"error": "AI Copilot is disabled."}).WithStatus(404)
	}
	var f struct {
		Scope string `json:"scope"`
	}
	if r.BindInto(&f) != nil || !crm.ValidScope(f.Scope) || !operators.CanScope(r, f.Scope) {
		return web.JSON(map[string]string{"error": "Invalid or unauthorized contact scope."}).WithStatus(403)
	}
	principals := []string{"role:support"}
	if role == "admin" {
		principals = []string{"role:admin", "role:support"}
	}
	draft, err := crm.GenerateCopilotDraft(r, "default", f.Scope, operators.Username(r), principals)
	if err != nil {
		status := 422
		if strings.Contains(strings.ToLower(err.Error()), "not configured") || strings.Contains(strings.ToLower(err.Error()), "unavailable") {
			status = 503
		}
		return web.JSON(map[string]string{"error": err.Error()}).WithStatus(status)
	}
	if failed := recordAudit(r, "crm.copilot.draft", "contact", f.Scope, "success", map[string]any{"provider": draft.Provider, "model": draft.Model}); failed != nil {
		return web.JSON(map[string]string{"error": "Copilot draft generated but audit logging failed."}).WithStatus(503)
	}
	return web.JSON(map[string]any{"draft": draft, "sent": false})
}
