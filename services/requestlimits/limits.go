// Package requestlimits centralizes ChiChi's application-level request limits.
// Limits are enforced by the framework cache store, so production deployments
// must use a shared cache store such as database or redis rather than memory.
package requestlimits

import (
	"time"

	"go.laravel.com/rate"
)

var (
	AdminRequests     = rate.PerMinute(300)
	AdminAuthFailures = rate.Per(10, 5*time.Minute)
	WebChatSession    = rate.PerMinute(30)
	WebChatMessages   = rate.PerMinute(120)
	WebChatStream     = rate.PerMinute(60)
	MCPRequests       = rate.PerMinute(120)
)
