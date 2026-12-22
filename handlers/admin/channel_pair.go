package admin

import (
	"app/services"
	"app/services/operators"
	"go.laravel.com/web"
)

// ChannelAutoPair resolves an already-authenticated GOWA device by phone
// number or GramRift profile by Instagram username, configures the gateway
// webhook and saves the encrypted connection. Secrets never leave the server.
func ChannelAutoPair(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	var f services.AutoPairInput
	if r.BindInto(&f) != nil {
		return web.JSON(services.AutoPairResult{OK: false, Status: "failed", Message: "Invalid auto-pair request."}).WithStatus(422)
	}
	if len(f.Type) > 32 || len(f.GatewayID) > 64 || len(f.Revision) > 64 || len(f.URL) > 2048 ||
		len(f.Username) > 512 || len(f.Password) > 4096 || len(f.Phone) > 64 ||
		len(f.InstagramUsername) > 128 || len(f.Profile) > 191 || len(f.WebhookURL) > 2048 || len(f.Allowed) > 1000 {
		return web.JSON(services.AutoPairResult{OK: false, Status: "failed", Message: "Auto-pair request is too large or invalid."}).WithStatus(422)
	}
	result, err := services.AutoPairChannel(r, f)
	if err != nil {
		result = services.AutoPairResult{OK: false, Status: "failed", Message: err.Error(), GatewayID: f.GatewayID, Type: f.Type}
	}
	outcome := "success"
	if !result.OK {
		outcome = "failure"
	}
	_ = recordAudit(r, "channel.auto_pair", "gateway", result.GatewayID, outcome, map[string]any{"type": result.Type, "status": result.Status})
	return web.JSON(result)
}
