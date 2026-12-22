package services

import (
	"context"
	"strings"

	"app/services/gateways"
	"go.laravel.com/config"
)

func boolOption(env *config.Env, key string, fallback bool) bool {
	value, ok := env.Lookup(key)
	if !ok {
		return fallback
	}
	return strings.TrimSpace(value) == "true"
}

// AutomaticRepliesEnabled reports whether an inbound message may enter the
// automatic AI reply pipeline. All three independent controls must permit it.
func (s *Services) AutomaticRepliesEnabled() bool {
	return s != nil && s.InboundEnabled && s.AutoReplyEnabled && s.LiveEnabled && !s.GatewayConfigInvalid
}

// OutboundAuthorizedContext binds the global live-outbound decision to the
// context consumed by the lowest-level gateway delivery methods.
func (s *Services) OutboundAuthorizedContext(ctx context.Context) context.Context {
	allowed := s != nil && s.LiveEnabled && !s.GatewayConfigInvalid
	return gateways.WithOutboundAuthorization(ctx, allowed)
}

func (s *Services) OperatingMode() string {
	if s == nil {
		return "unknown"
	}
	switch {
	case s.AutomaticRepliesEnabled():
		return "live_auto_reply"
	case s.InboundEnabled && s.LiveEnabled:
		return "live_inbound_persist_only"
	case s.InboundEnabled && !s.LiveEnabled && !s.AutoReplyEnabled:
		return "inbound_only"
	case s.InboundEnabled:
		return "inbound_only_auto_reply_blocked"
	case s.LiveEnabled:
		return "live_inbound_disabled"
	default:
		return "disabled"
	}
}
