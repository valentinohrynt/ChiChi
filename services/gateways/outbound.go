package gateways

import (
	"context"
	"log/slog"
)

type outboundAuthorizationKey struct{}

// WithOutboundAuthorization records whether live outbound delivery is
// authorized for this operation. Contexts without an explicit true decision
// are denied by every outbound gateway method.
func WithOutboundAuthorization(ctx context.Context, allowed bool) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, outboundAuthorizationKey{}, allowed)
}

func OutboundAuthorized(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	allowed, ok := ctx.Value(outboundAuthorizationKey{}).(bool)
	return ok && allowed
}

func blockedOutbound(ctx context.Context, operation string) {
	if ctx == nil {
		ctx = context.Background()
	}
	slog.WarnContext(ctx, "outbound_delivery_blocked", "operation", operation, "reason", "outbound_authorization_disabled")
}
