package admin

import (
	"strings"
	"time"

	"app/services"
	"app/services/mcpserver"
	"app/services/operators"

	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

func mcpEnabled(r *web.Request) bool {
	return services.From(r).Features.MCPServerEnabled
}

func MCPIndex(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	if !mcpEnabled(r) {
		return inertia.Render("MCP", inertia.Props{"role": "admin", "enabled": false, "tokens": []any{}})
	}
	tokens, err := mcpserver.ListTokens(r, "default")
	if err != nil {
		return web.Abort(503)
	}
	return inertia.Render("MCP", inertia.Props{
		"role": "admin", "enabled": true, "tokens": tokens,
		"available_tools": mcpserver.DefaultReadOnlyTools(),
		"endpoint":        "/api/mcp",
	})
}

func MCPSave(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	if !mcpEnabled(r) {
		return web.Abort(404)
	}
	var f struct {
		Action  string     `json:"action"`
		ID      string     `json:"id"`
		Label   string     `json:"label"`
		Tools   []string   `json:"tools"`
		Expires *time.Time `json:"expires,omitempty"`
	}
	if r.BindInto(&f) != nil {
		return web.JSON(map[string]string{"error": "Invalid request."}).WithStatus(422)
	}
	switch f.Action {
	case "create":
		if f.Expires != nil && !f.Expires.After(time.Now().UTC()) {
			return web.JSON(map[string]string{"error": "Expiry must be in the future."}).WithStatus(422)
		}
		raw, token, err := mcpserver.CreateToken(r, "default", strings.TrimSpace(f.Label), f.Tools, f.Expires)
		if err != nil {
			return web.JSON(map[string]string{"error": err.Error()}).WithStatus(422)
		}
		if err := recordAudit(r, "mcp_token.create", "mcp_token", token.ID, "success", map[string]any{"label": token.Label, "tools": token.Tools}); err != nil {
			return web.JSON(map[string]string{"error": "Token created but audit logging failed."}).WithStatus(503)
		}
		// Raw token is returned exactly once in this response; only its hash is stored.
		return web.JSON(map[string]any{"token": raw, "record": token})
	case "revoke":
		if f.ID == "" {
			return web.JSON(map[string]string{"error": "Token ID required."}).WithStatus(422)
		}
		if err := mcpserver.RevokeToken(r, "default", f.ID); err != nil {
			return web.JSON(map[string]string{"error": err.Error()}).WithStatus(422)
		}
		if err := recordAudit(r, "mcp_token.revoke", "mcp_token", f.ID, "success", nil); err != nil {
			return web.JSON(map[string]string{"error": "Token revoked but audit logging failed."}).WithStatus(503)
		}
		return web.JSON(map[string]any{"revoked": true})
	default:
		return web.JSON(map[string]string{"error": "Unsupported action."}).WithStatus(422)
	}
}
