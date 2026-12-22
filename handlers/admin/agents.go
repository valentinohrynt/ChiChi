package admin

import (
	"app/services"
	"app/services/agent"
	"app/services/agent/providers"
	"app/services/integrations"
	"app/services/operators"
	"context"
	"encoding/json"
	"errors"
	"go.laravel.com/cache"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
	"strings"
	"time"
)

func AgentStudio(r *web.Request) *web.Response { return renderAgentStudio(r, nil) }
func renderAgentStudio(r *web.Request, play any) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	s, revision, e := agent.LoadStudio(r)
	if e != nil {
		return web.Abort(503)
	}
	docs, e := agent.ListDocuments(r)
	if e != nil {
		return web.Abort(503)
	}
	gatewayIDs := []string{}
	for id := range services.From(r).Gateways {
		gatewayIDs = append(gatewayIDs, id)
	}
	revisions, e := agent.StudioRevisions(r)
	if e != nil {
		return web.Abort(503)
	}
	v := services.From(r).Vector
	embedding := agent.DocumentEmbedding{Key: v.VoyageKey, Model: v.Model}
	progress, e := agent.DocumentProgress(r, embedding)
	if e != nil {
		return web.Abort(503)
	}
	tools, e := integrations.Entries(r)
	if e != nil {
		return web.Abort(503)
	}
	choices := []map[string]any{}
	for _, t := range tools {
		choices = append(choices, map[string]any{"id": t.ID, "enabled": t.Enabled, "description": t.Tool.Description})
	}
	providerConfigs := []map[string]any{}
	modelRoutes := []map[string]any{}
	flags := services.From(r).Features
	if flags.UnifiedProviderEnabled {
		if configs, e := providers.ListStoredForWorkspace(r, "default"); e == nil {
			for _, cfg := range configs {
				providerConfigs = append(providerConfigs, map[string]any{"id": cfg.ID, "display_name": cfg.DisplayName, "type": cfg.Type, "model": cfg.Model, "enabled": cfg.Enabled})
			}
		}
		if routes, e := providers.ListRoutesForWorkspace(r, "default"); e == nil {
			for _, route := range routes {
				modelRoutes = append(modelRoutes, map[string]any{"id": route.ID, "primary": route.Primary, "fallbacks": route.Fallbacks, "enabled": true})
			}
		}
	}
	return inertia.Render("Agents", inertia.Props{"business": workspaceBusinessName(r), "agent_templates": agent.BuiltinAgentTemplates(), "custom_tools": choices, "role": "admin", "playground": play, "revisions": revisions, "embedding_ready": embedding.Ready(), "index_progress": progress, "studio": s.Public(), "revision": revision, "documents": docs, "gateways": gatewayIDs, "result": r.URL.Query().Get("result"), "error": r.URL.Query().Get("error"), "features": map[string]bool{"unified_provider_enabled": flags.UnifiedProviderEnabled, "model_fallback_enabled": flags.ModelFallbackEnabled}, "provider_configs": providerConfigs, "model_routes": modelRoutes})
}
func SaveAgentStudio(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	var f struct {
		Snapshot string `json:"snapshot"`
		Revision string `json:"revision"`
	}
	if r.BindInto(&f) != nil || len(f.Snapshot) > 28000 {
		return web.Abort(422)
	}
	var s agent.StudioConfig
	d := json.NewDecoder(strings.NewReader(f.Snapshot))
	d.DisallowUnknownFields()
	if d.Decode(&s) != nil || !json.Valid([]byte(f.Snapshot)) {
		return web.Abort(422)
	}
	base, _, e := services.AIConfig(r)
	if e != nil {
		return web.Abort(503)
	}
	old, rev, e := agent.LoadStudio(r)
	if e != nil {
		return web.Abort(503)
	}
	if rev != f.Revision {
		return web.Abort(409)
	}
	fail := func(message string) *web.Response {
		if isInertiaRequest(r) {
			return redirectWithMessage("/admin/agents?result=failed", "error", message)
		}
		return web.Text(message).WithStatus(422)
	}
	s.MergeKeys(old)
	for _, p := range s.Agents {
		if p.ProviderID == "" && p.RouteID == "" && (p.Provider != "" || p.Model != "" || p.Key != "") {
			if _, e := p.ModelConfig(base); e != nil {
				return fail("Invalid agent provider/model/key configuration.")
			}
		}
	}
	if e := agent.ValidateStudioIntegrations(r, s, "default"); e != nil {
		return fail(e.Error())
	}
	for id := range s.Gateways {
		if _, ok := services.From(r).Gateways[id]; !ok {
			return fail("Unknown gateway assignment.")
		}
	}
	if e = agent.SaveStudio(r, s, f.Revision); e != nil {
		return fail(e.Error())
	}
	if e = recordAudit(r, "agent_studio.publish", "agent_studio", "default", "success", map[string]any{"agents": len(s.Agents), "default": s.Default, "revision": f.Revision}); e != nil {
		return web.Text("Studio saved but audit logging failed.").WithStatus(503)
	}
	return web.Redirect("/admin/agents?result=saved")
}
func AgentDocument(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	var f struct {
		Action   string `json:"action"`
		ID       string `json:"id"`
		Title    string `json:"title"`
		Text     string `json:"text"`
		Filename string `json:"filename"`
		Data     string `json:"data"`
		Return   string `json:"return"`
	}
	if r.BindInto(&f) != nil {
		return web.Abort(422)
	}
	resultTarget := func(result string, errText string) *web.Response {
		base := "/admin/agents?result=" + result
		if f.Return == "onboarding" {
			base = "/admin/onboarding?step=5&result=" + result
		} else if f.Return == "knowledge" {
			base = "/admin?section=knowledge&operation=" + map[bool]string{true: "saved", false: "failed"}[result != "failed"]
		}
		if errText != "" {
			return redirectWithMessage(base, "error", errText)
		}
		return web.Redirect(base)
	}
	failDocument := func(message string) *web.Response {
		if isInertiaRequest(r) {
			return resultTarget("failed", message)
		}
		return web.Text(message).WithStatus(422)
	}
	if f.Action == "delete" {
		if e := agent.DeleteDocument(r, f.ID); e != nil {
			return failDocument(e.Error())
		}
		return resultTarget("deleted", "")
	}
	if f.Action == "index" {
		v := services.From(r).Vector
		if _, e := agent.IndexDocument(r, f.ID, agent.DocumentEmbedding{Key: v.VoyageKey, Model: v.Model}); e != nil {
			return failDocument(e.Error())
		}
		return resultTarget("indexed", "")
	}
	if f.Action != "upload" {
		return web.Abort(422)
	}
	body := f.Text
	if f.Data != "" {
		var e error
		body, e = agent.ExtractDocument(r, f.Filename, f.Data)
		if e != nil {
			return failDocument(e.Error())
		}
	}
	if _, e := agent.SaveDocument(r, f.Title, body); e != nil {
		return failDocument(e.Error())
	}
	return resultTarget("uploaded", "")
}

func AgentRollback(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	var f struct {
		Revision string `json:"revision"`
		Target   string `json:"target"`
	}
	if r.BindInto(&f) != nil {
		return web.Abort(422)
	}
	old, e := agent.ReadStudioRevision(r, f.Target)
	if e != nil {
		return web.Abort(422)
	}
	current, rev, e := agent.LoadStudio(r)
	if e != nil {
		return web.Abort(503)
	}
	if rev != f.Revision {
		return web.Abort(409)
	}
	for i := range old.Agents {
		old.Agents[i].Key = ""
	}
	old.MergeKeys(current)
	base, _, e := services.AIConfig(r)
	if e != nil {
		return web.Abort(503)
	}
	for _, p := range old.Agents {
		if p.ProviderID == "" && p.RouteID == "" && (p.Provider != "" || p.Model != "" || p.Key != "") {
			if _, e := p.ModelConfig(base); e != nil {
				return web.Text("Restore requires valid current provider credentials.").WithStatus(422)
			}
		}
	}
	if e := agent.ValidateStudioIntegrations(r, old, "default"); e != nil {
		return web.Text("Restore unavailable: " + e.Error()).WithStatus(422)
	}
	if e = agent.SaveStudio(r, old, f.Revision); e != nil {
		return web.Text("Rollback unavailable; verify document assignments and current revision.").WithStatus(422)
	}
	if e = recordAudit(r, "agent_studio.rollback", "agent_studio", "default", "success", map[string]any{"target": f.Target}); e != nil {
		return web.Text("Studio rolled back but audit logging failed.").WithStatus(503)
	}
	return web.Redirect("/admin/agents?result=restored")
}
func AgentPlayground(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	var f struct {
		AgentID        string       `json:"agent_id"`
		Question       string       `json:"question"`
		History        []agent.Turn `json:"history"`
		ConversationID string       `json:"conversation_id,omitempty"`
	}
	if r.BindInto(&f) != nil || strings.TrimSpace(f.Question) == "" || len(f.Question) > 4000 || len(f.History) > 6 {
		return web.Abort(422)
	}
	for _, t := range f.History {
		if len(t.Customer) > 4000 || len(t.Assistant) > 8000 {
			return web.Abort(422)
		}
	}
	s, studioRev, e := agent.LoadStudio(r)
	if e != nil {
		return web.Abort(503)
	}
	var runtime *agent.StudioRuntime
	if f.AgentID != "" {
		p, ok := s.Find(f.AgentID)
		if !ok {
			return web.Abort(422)
		}
		runtime = &agent.StudioRuntime{Config: s, Current: p}
	}
	base, _, e := services.AIConfig(r)
	if e != nil {
		return web.Abort(503)
	}
	businessLanguage := ""
	if businessProfile, _, e := services.LoadBusinessProfile(r); e == nil {
		businessLanguage = businessProfile.Language
	}
	v := services.From(r).Vector
	trace := []agent.TraceStep{}
	answer := ""
	status := "ok"
	acquired, e := cache.Lock("chichi:agent:playground", 120*time.Second).Run(r, func(ctx context.Context) error {
		ctx, cancel := context.WithTimeout(ctx, 100*time.Second)
		defer cancel()
		var err error
		answer, err = agent.Run(ctx, base, f.Question, f.History, "", agent.RunOptions{Studio: runtime, Vector: v, DefaultLanguage: businessLanguage, Embedding: agent.DocumentEmbedding{Key: v.VoyageKey, Model: v.Model}, SessionID: f.ConversationID, Workspace: "default", AgentRevision: studioRev, ReadOnly: true, Trace: func(t agent.TraceStep) { trace = append(trace, t) }})
		if errors.Is(err, agent.ErrHumanHandoff) {
			status = "human_handoff"
			answer = "Conversation held for a human (simulation only)."
		} else if err != nil {
			status = "failed"
			answer = "Agent execution failed. Review provider configuration and trace."
		}
		return nil
	})
	if e != nil || !acquired {
		return web.Abort(409)
	}
	return web.JSON(map[string]any{"status": status, "answer": answer, "trace": trace})
}
