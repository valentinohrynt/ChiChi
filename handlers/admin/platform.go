package admin

import (
	"app/services"
	"app/services/agent"
	"app/services/analytics"
	"app/services/automation"
	"app/services/crm"
	"app/services/inbox"
	"app/services/integrations"
	"app/services/operators"
	"app/services/workspacedirectory"
	"context"
	"encoding/json"
	"go.laravel.com/cache"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
	"strconv"
	"strings"
	"time"
)

func ToolIndex(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	entries, e := integrations.Entries(r)
	if e != nil {
		return web.Abort(503)
	}
	actions, e := integrations.Actions(r)
	if e != nil {
		return web.Abort(503)
	}
	return inertia.Render("Platform", inertia.Props{"business": workspaceBusinessName(r), "role": "admin", "section": "tools", "tools": entries, "actions": actions, "result": r.URL.Query().Get("result")})
}
func ToolSave(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	var f struct {
		Snapshot string `json:"snapshot"`
		Revision string `json:"revision"`
	}
	if r.BindInto(&f) != nil || len(f.Snapshot) > 16000 {
		return web.Abort(422)
	}
	var t integrations.Tool
	d := json.NewDecoder(strings.NewReader(f.Snapshot))
	d.DisallowUnknownFields()
	if d.Decode(&t) != nil || !json.Valid([]byte(f.Snapshot)) {
		return web.Abort(422)
	}
	if t.Kind == "catalog_query" {
		n, e := db.SelectOne[int64](r, "select count(*) from chichi_data_sources where id=?", t.SourceID)
		if e != nil || n != 1 {
			return web.Text("Unknown catalog source.").WithStatus(422)
		}
	}
	if e := integrations.Save(r, t, f.Revision); e != nil {
		return web.Text(e.Error()).WithStatus(422)
	}
	if e := recordAudit(r, "tool.save", "custom_tool", t.ID, "success", map[string]any{"kind": t.Kind, "enabled": t.Enabled}); e != nil {
		return web.Text("Tool saved but audit logging failed.").WithStatus(503)
	}
	return web.Redirect("/admin/tools?result=saved")
}
func ToolReview(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	var f struct {
		ID           string `json:"id"`
		Decision     string `json:"decision"`
		Confirmation string `json:"confirmation"`
	}
	if r.BindInto(&f) != nil || len(f.ID) != 64 {
		return web.Abort(422)
	}
	if f.Decision == "approve" && f.Confirmation != "APPROVE" || f.Decision == "reconcile" && f.Confirmation != "REVIEWED" {
		return web.Abort(422)
	}
	// Recheck the originating conversation and live agent's current tool grant.
	actions, e := integrations.Actions(r)
	if e != nil {
		return web.Abort(503)
	}
	var a integrations.Action
	for _, x := range actions {
		if x.ID == f.ID {
			a = x
			break
		}
	}
	if a.ID == "" {
		return web.Abort(404)
	}
	acquired, e := cache.Lock("chichi:conversation:"+a.Scope, 80*time.Second).Run(r, func(ctx context.Context) error {
		return integrations.Review(ctx, f.ID, f.Decision, func(ctx context.Context, a integrations.Action) bool {
			cfg := services.From(ctx)
			if !cfg.LiveEnabled || cfg.GatewayConfigInvalid {
				return false
			}
			row, e := inbox.Load(ctx, a.EventKey)
			if e != nil || row.Scope != a.Scope || row.Status != "sent" || row.RemoteChange != nil || row.OutgoingChange != nil || row.Answer == nil {
				return false
			}
			c, ok := cfg.Gateways[row.GatewayID]
			if !ok || !c.Enabled || c.RouteHash() != row.RouteHash {
				return false
			}
			m, e := row.Message(ctx)
			if e != nil || !c.AllowsMessage(m) {
				return false
			}
			if strings.HasPrefix(a.AgentID, "automation:") {
				return automation.Authorizes(ctx, a)
			}
			answer, e := crypt.DecryptString(ctx, *row.Answer)
			if e != nil || !strings.Contains(answer, "Reference: "+a.ID[:12]) {
				return false
			}
			s, _, e := agent.LoadStudio(ctx)
			if e != nil {
				return false
			}
			p, ok := s.Find(a.AgentID)
			if !ok {
				return false
			}
			for _, id := range p.CustomTools {
				if id == a.ToolID {
					return true
				}
			}
			return false
		})
	})
	if e != nil || !acquired {
		return web.Text("Action rejected or busy. Verify state, current authorization and live configuration.").WithStatus(409)
	}
	if e := recordAudit(r, "tool.review", "custom_tool", f.ID, "success", map[string]any{"decision": f.Decision}); e != nil {
		return web.Text("Review recorded but audit logging failed.").WithStatus(503)
	}
	return web.Redirect("/admin/tools?result=reviewed")
}
func CRMIndex(r *web.Request) *web.Response {
	role := operators.Role(r)
	if role != "admin" && role != "support" && role != "viewer" {
		return web.Abort(403)
	}
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	if offset < 0 {
		offset = 0
	}
	contacts, summaries, e := crm.Contacts(r, offset)
	if e != nil {
		return web.Abort(503)
	}
	teams := []operators.Team{}
	assignments := []operators.TeamAssignment{}
	if role == "admin" {
		teams, e = operators.Teams(r)
		if e != nil {
			return web.Abort(503)
		}
		ids := []string{}
		for _, c := range contacts {
			ids = append(ids, c.Scope)
		}
		if len(ids) > 0 {
			assignments, e = db.Select[operators.TeamAssignment](r, "select scope,team_id from chichi_contact_teams where scope in (?)", db.In(ids))
			if e != nil {
				return web.Abort(503)
			}
		}
	}
	s, _, e := agent.LoadStudio(r)
	if e != nil {
		return web.Abort(503)
	}
	agents := []map[string]string{}
	for _, p := range s.Agents {
		agents = append(agents, map[string]string{"id": p.ID, "name": p.Name})
	}
	type owner struct {
		Username string `json:"username"`
	}
	owners, e := db.Select[owner](r, "select username from chichi_operators where enabled=? and role=? order by username", true, "support")
	if e != nil {
		return web.Abort(503)
	}
	fields := []crm.FieldDefinition{}
	rules := []crm.ScoringRule{}
	segments := []crm.Segment{}
	pipelines := []crm.PipelineDefinition{}
	advanced := services.From(r).Features.AdvancedCRMEnabled
	if advanced {
		fields, e = crm.ListFieldDefinitions(r, "default")
		if e != nil {
			return web.Abort(503)
		}
		rules, e = crm.ListScoringRules(r, "default")
		if e != nil {
			return web.Abort(503)
		}
		segments, e = crm.ListSegments(r, "default")
		if e != nil {
			return web.Abort(503)
		}
		pipelines, e = crm.ListPipelines(r, "default")
		if e != nil {
			return web.Abort(503)
		}
	}
	return inertia.Render("Platform", inertia.Props{"business": workspaceBusinessName(r), "scoped": operators.Scoped(r), "teams": teams, "team_assignments": assignments, "role": role, "section": "crm", "contacts": contacts, "summaries": summaries, "agents": agents, "owners": owners, "offset": offset, "result": r.URL.Query().Get("result"), "error": r.URL.Query().Get("error"), "advanced_crm_enabled": advanced, "crm_fields": fields, "crm_rules": rules, "crm_segments": segments, "crm_pipelines": pipelines, "copilot_enabled": services.From(r).Features.AICopilotEnabled})
}
func CRMSave(r *web.Request) *web.Response {
	role := operators.Role(r)
	if role != "admin" && role != "support" {
		return web.Abort(403)
	}
	var f struct {
		Scope    string      `json:"scope"`
		Revision string      `json:"revision"`
		Stage    string      `json:"stage"`
		Assignee string      `json:"assignee"`
		Profile  crm.Profile `json:"profile"`
	}
	if r.BindInto(&f) != nil {
		return web.Abort(422)
	}
	if !operators.CanScope(r, f.Scope) {
		return web.Abort(404)
	}
	if role != "admin" {
		current, e := crm.Get(r, f.Scope)
		if e != nil {
			return web.Abort(503)
		}
		if current.Profile.Agent != f.Profile.Agent {
			return web.Abort(403)
		}
	}
	if f.Profile.Agent != "" {
		s, _, e := agent.LoadStudio(r)
		if e != nil {
			return web.Abort(503)
		}
		if _, ok := s.Find(f.Profile.Agent); !ok {
			return web.Abort(422)
		}
	}
	if e := crm.Save(r, f.Scope, f.Revision, f.Profile, f.Stage, f.Assignee); e != nil {
		if isInertiaRequest(r) {
			return redirectWithMessage("/admin/crm?result=failed", "error", e.Error())
		}
		return web.Text(e.Error()).WithStatus(422)
	}
	return web.Redirect("/admin/crm?result=saved")
}
func CRMLink(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	var f struct {
		Scope        string `json:"scope"`
		Other        string `json:"other"`
		Action       string `json:"action"`
		Confirmation string `json:"confirmation"`
	}
	if r.BindInto(&f) != nil {
		return web.Abort(422)
	}
	var e error
	if f.Action == "link" {
		e = crm.Link(r, f.Scope, f.Other, f.Confirmation == "VERIFIED")
	} else if f.Action == "unlink" {
		e = crm.Unlink(r, f.Scope)
	} else {
		return web.Abort(422)
	}
	if e != nil {
		return web.Text(e.Error()).WithStatus(422)
	}
	return web.Redirect("/admin/crm?result=updated")
}
func AutomationIndex(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	entries, e := automation.Entries(r)
	if e != nil {
		return web.Abort(503)
	}
	runs, e := automation.Recent(r)
	if e != nil {
		return web.Abort(503)
	}
	gateways := []string{}
	for id := range services.From(r).Gateways {
		gateways = append(gateways, id)
	}
	s, _, e := agent.LoadStudio(r)
	if e != nil {
		return web.Abort(503)
	}
	agents := []map[string]string{}
	for _, p := range s.Agents {
		agents = append(agents, map[string]string{"id": p.ID, "name": p.Name})
	}
	type owner struct {
		Username string `json:"username"`
	}
	owners, e := db.Select[owner](r, "select username from chichi_operators where enabled=? and role=? order by username", true, "support")
	if e != nil {
		return web.Abort(503)
	}
	return inertia.Render("Platform", inertia.Props{"business": workspaceBusinessName(r), "role": "admin", "section": "automation", "rules": entries, "runs": runs, "gateways": gateways, "agents": agents, "owners": owners, "result": r.URL.Query().Get("result"), "error": r.URL.Query().Get("error")})
}
func AutomationSave(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	var f struct {
		Snapshot string `json:"snapshot"`
		Revision string `json:"revision"`
	}
	if r.BindInto(&f) != nil || len(f.Snapshot) > 12000 {
		return web.Abort(422)
	}
	var rule automation.Rule
	d := json.NewDecoder(strings.NewReader(f.Snapshot))
	d.DisallowUnknownFields()
	if d.Decode(&rule) != nil || !json.Valid([]byte(f.Snapshot)) {
		return web.Abort(422)
	}
	s, _, e := agent.LoadStudio(r)
	if e != nil {
		return web.Abort(503)
	}
	failAutomation := func(message string) *web.Response {
		if isInertiaRequest(r) {
			return redirectWithMessage("/admin/automation?result=failed", "error", message)
		}
		return web.Text(message).WithStatus(422)
	}
	if rule.Gateway != "" {
		if _, ok := services.From(r).Gateways[rule.Gateway]; !ok {
			return failAutomation("Choose an available messaging channel.")
		}
	}
	for _, v := range rule.AllSteps() {
		if v.Action == "external_approval" {
			d, e := integrations.ParseDraft(v.Value)
			if e != nil {
				return failAutomation("External action configuration is invalid.")
			}
			if _, e = integrations.ValidateDraft(r, d); e != nil {
				return failAutomation("Select an enabled approval tool and valid fixed arguments.")
			}
		}
		if v.Action == "assign_agent" && v.Value != "" {
			if _, ok := s.Find(v.Value); !ok {
				return failAutomation("Choose an available AI assistant.")
			}
		}
		if v.Action == "assign_operator" && v.Value != "" {
			n, e := db.SelectOne[int64](r, "select count(*) from chichi_operators where username=? and role=? and enabled=?", v.Value, "support", true)
			if e != nil || n != 1 {
				return failAutomation("Choose an enabled support employee.")
			}
		}
	}
	if e = automation.Save(r, rule, f.Revision); e != nil {
		return failAutomation(e.Error())
	}
	return web.Redirect("/admin/automation?result=saved")
}
func AnalyticsIndex(r *web.Request) *web.Response {
	role := operators.Role(r)
	if role != "admin" && role != "viewer" && role != "support" {
		return web.Abort(403)
	}
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	report, e := analytics.Build(r, days)
	if e != nil {
		return web.Abort(503)
	}
	return inertia.Render("Platform", inertia.Props{"business": workspaceBusinessName(r), "role": role, "section": "analytics", "report": report})
}

func ToolDiscover(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	var f struct {
		Endpoint string `json:"endpoint"`
		Token    string `json:"token"`
		ID       string `json:"id"`
		Protocol string `json:"protocol"`
	}
	if r.BindInto(&f) != nil {
		return web.Abort(422)
	}
	ctx, cancel := context.WithTimeout(r, 35*time.Second)
	defer cancel()
	items, e := integrations.Discover(ctx, f.Endpoint, f.Token, f.ID, f.Protocol)
	if e != nil {
		return web.JSON(map[string]any{"error": "Discovery failed. Verify HTTPS endpoint, bearer token and supported protocol."}).WithStatus(422)
	}
	return web.JSON(map[string]any{"tools": items})
}

func FeedbackIssue(r *web.Request) *web.Response {
	role := operators.Role(r)
	if role != "admin" && role != "support" {
		return web.Abort(403)
	}
	var f struct {
		MessageID int64 `json:"message_id"`
	}
	if r.BindInto(&f) != nil {
		return web.Abort(422)
	}
	if !operators.CanMessage(r, f.MessageID) {
		return web.Abort(404)
	}
	token, e := crm.IssueFeedback(r, f.MessageID)
	if e != nil {
		return web.JSON(map[string]string{"error": "A delivered reply without submitted feedback is required."}).WithStatus(422)
	}
	return web.JSON(map[string]string{"path": "/feedback/" + token})
}
func Workspaces(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	links, e := workspacedirectory.Load()
	if e != nil {
		return web.Text("Invalid workspace directory configuration.").WithStatus(422)
	}
	return inertia.Render("Platform", inertia.Props{"business": workspaceBusinessName(r), "role": "admin", "section": "workspaces", "workspaces": links})
}

func ToolOAuthBegin(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	var f struct {
		ID string `json:"id"`
	}
	if r.BindInto(&f) != nil {
		return web.Abort(422)
	}
	link, e := integrations.BeginOAuth(r, f.ID)
	if e != nil {
		return web.JSON(map[string]string{"error": "Save valid OAuth settings first."}).WithStatus(422)
	}
	return web.JSON(map[string]string{"url": link})
}
func ToolOAuthCallback(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	if r.URL.Query().Get("error") != "" || integrations.CompleteOAuth(r, r.URL.Query().Get("state"), r.URL.Query().Get("code")) != nil {
		return web.Text("OAuth authorization failed. Restart authorization from the tool dashboard.").WithStatus(422)
	}
	return web.Redirect("/admin/tools?result=oauth_connected")
}

func TeamSave(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	var t operators.Team
	if r.BindInto(&t) != nil {
		return web.Abort(422)
	}
	if e := operators.SaveTeam(r, t); e != nil {
		return web.Text(e.Error()).WithStatus(422)
	}
	return web.Redirect("/admin/crm?result=team_saved")
}
func ContactTeam(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	var f struct {
		Scope  string `json:"scope"`
		TeamID string `json:"team_id"`
	}
	if r.BindInto(&f) != nil {
		return web.Abort(422)
	}
	if e := operators.SetContactTeam(r, f.Scope, f.TeamID); e != nil {
		return web.Text(e.Error()).WithStatus(422)
	}
	return web.Redirect("/admin/crm?result=team_assigned")
}

func FinanceIndex(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	invoices, e := analytics.Invoices(r)
	if e != nil {
		return web.Abort(503)
	}
	revenue, totals, e := analytics.RevenueReport(r)
	if e != nil {
		return web.Abort(503)
	}
	return inertia.Render("Finance", inertia.Props{"role": "admin", "invoices": invoices, "revenue": revenue, "totals": totals, "result": r.URL.Query().Get("result")})
}
func FinanceSave(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	var f struct {
		Action       string            `json:"action"`
		CSV          string            `json:"csv"`
		Confirmation string            `json:"confirmation"`
		Revenue      analytics.Revenue `json:"revenue"`
	}
	if r.BindInto(&f) != nil {
		return web.Abort(422)
	}
	var e error
	switch f.Action {
	case "invoices":
		if f.Confirmation != "VERIFIED" {
			return web.Abort(422)
		}
		var rows []analytics.Invoice
		rows, e = analytics.ParseInvoiceCSV(f.CSV)
		if e == nil {
			e = analytics.SaveInvoices(r, rows)
		}
	case "revenue":
		e = analytics.RecordRevenue(r, f.Revenue, f.Confirmation)
	default:
		return web.Abort(422)
	}
	if e != nil {
		return web.Text(e.Error()).WithStatus(422)
	}
	return web.Redirect("/admin/finance?result=saved")
}
