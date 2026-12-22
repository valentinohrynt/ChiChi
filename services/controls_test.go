package services

import (
	"context"
	"testing"

	"app/services/gateways"
	"go.laravel.com/config"
)

func TestInboundAndAutoReplyControlDefaultsAndIndependence(t *testing.T) {
	legacy := New(config.NewEnv(map[string]string{"CHICHI_GO_LIVE": "true"}), nil)
	if !legacy.LiveEnabled || !legacy.InboundEnabled || !legacy.AutoReplyEnabled || !legacy.AutomaticRepliesEnabled() || legacy.OperatingMode() != "live_auto_reply" {
		t.Fatalf("legacy live defaults: %#v mode=%s", legacy, legacy.OperatingMode())
	}

	cases := []struct {
		name       string
		env        map[string]string
		live       bool
		inbound    bool
		auto       bool
		effective  bool
		mode       string
		outboundOK bool
	}{
		{
			name: "inbound only",
			env: map[string]string{
				"CHICHI_GO_LIVE": "false", "CHICHI_INBOUND_ENABLED": "true", "CHICHI_AUTO_REPLY_ENABLED": "false",
			},
			live: false, inbound: true, auto: false, effective: false, mode: "inbound_only", outboundOK: false,
		},
		{
			name: "auto reply requested without live",
			env: map[string]string{
				"CHICHI_GO_LIVE": "false", "CHICHI_INBOUND_ENABLED": "true", "CHICHI_AUTO_REPLY_ENABLED": "true",
			},
			live: false, inbound: true, auto: true, effective: false, mode: "inbound_only_auto_reply_blocked", outboundOK: false,
		},
		{
			name: "auto reply without inbound",
			env: map[string]string{
				"CHICHI_GO_LIVE": "false", "CHICHI_INBOUND_ENABLED": "false", "CHICHI_AUTO_REPLY_ENABLED": "true",
			},
			live: false, inbound: false, auto: true, effective: false, mode: "disabled", outboundOK: false,
		},
		{
			name: "inbound persist with live auto off",
			env: map[string]string{
				"CHICHI_GO_LIVE": "true", "CHICHI_INBOUND_ENABLED": "true", "CHICHI_AUTO_REPLY_ENABLED": "false",
			},
			live: true, inbound: true, auto: false, effective: false, mode: "live_inbound_persist_only", outboundOK: true,
		},
		{
			name: "automatic replies fully enabled",
			env: map[string]string{
				"CHICHI_GO_LIVE": "true", "CHICHI_INBOUND_ENABLED": "true", "CHICHI_AUTO_REPLY_ENABLED": "true",
			},
			live: true, inbound: true, auto: true, effective: true, mode: "live_auto_reply", outboundOK: true,
		},
		{
			name: "auto reply alone never enables inbound",
			env: map[string]string{
				"CHICHI_AUTO_REPLY_ENABLED": "true",
			},
			live: false, inbound: false, auto: true, effective: false, mode: "disabled", outboundOK: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := New(config.NewEnv(tc.env), nil)
			if svc.LiveEnabled != tc.live || svc.InboundEnabled != tc.inbound || svc.AutoReplyEnabled != tc.auto {
				t.Fatalf("flags live=%v inbound=%v auto=%v", svc.LiveEnabled, svc.InboundEnabled, svc.AutoReplyEnabled)
			}
			if svc.AutomaticRepliesEnabled() != tc.effective {
				t.Fatalf("effective automatic replies = %v", svc.AutomaticRepliesEnabled())
			}
			if svc.OperatingMode() != tc.mode {
				t.Fatalf("mode = %q, want %q", svc.OperatingMode(), tc.mode)
			}
			if got := gateways.OutboundAuthorized(svc.OutboundAuthorizedContext(context.Background())); got != tc.outboundOK {
				t.Fatalf("outbound authorization = %v, want %v", got, tc.outboundOK)
			}
		})
	}
}
