package admin

import (
	"app/services"
	"app/services/operators"
	"go.laravel.com/web"
)

// ChannelTest runs a real, non-destructive connectivity check for a saved
// channel connection. Secrets are never returned to the browser.
func ChannelTest(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	var f struct {
		ID string `json:"id"`
	}
	if r.BindInto(&f) != nil || f.ID == "" || len(f.ID) > 64 {
		return web.Abort(422)
	}
	result, err := services.TestChannelConnection(r, f.ID)
	if err != nil {
		return web.JSON(map[string]any{"ok": false, "supported": true, "status": "verification_required", "message": "We couldn't test this channel right now. Check that ChiChi is running and try again."}).WithStatus(503)
	}
	outcome := "success"
	if !result.OK {
		outcome = "failure"
	}
	_ = recordAudit(r, "channel.test", "gateway", f.ID, outcome, map[string]any{"status": result.Status, "supported": result.Supported})
	return web.JSON(result)
}
