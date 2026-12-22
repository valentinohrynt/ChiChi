package workflowapp

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"app/services"
	"app/services/gateways"
	"app/services/observability"
	"app/services/runtimeoptions"
	"app/services/speech"
	"app/services/workflow"
)

func configFloat(config map[string]any, key string, fallback float64) float64 {
	switch value := config[key].(type) {
	case float64:
		return value
	case int:
		return float64(value)
	case int64:
		return float64(value)
	case json.Number:
		if parsed, err := value.Float64(); err == nil {
			return parsed
		}
	}
	return fallback
}

func selectAudioGateway(ctx context.Context, gatewayID string) (string, gateways.Connection, error) {
	connections := services.From(ctx).Gateways
	gatewayID = strings.TrimSpace(gatewayID)
	if gatewayID != "" {
		connection, ok := connections[gatewayID]
		if !ok || !connection.SupportsOutboundAudio() {
			return "", gateways.Connection{}, errors.New("selected gateway is not available for outbound audio")
		}
		return gatewayID, connection, nil
	}
	ids := []string{}
	for id, connection := range connections {
		if connection.SupportsOutboundAudio() {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	if len(ids) == 0 {
		return "", gateways.Connection{}, errors.New("no configured gateway supports outbound audio")
	}
	if len(ids) > 1 {
		return "", gateways.Connection{}, errors.New("gateway_id required when multiple outbound-audio gateways are configured")
	}
	return ids[0], connections[ids[0]], nil
}

func outboundAudioEnvelope(connection gateways.Connection, target string) (gateways.Message, error) {
	target = strings.TrimSpace(target)
	if target == "" || len(target) > 191 || strings.ContainsAny(target, "\r\n\x00") {
		return gateways.Message{}, errors.New("valid audio recipient target required")
	}
	envelope := gateways.Message{Account: connection.Account, Chat: target, Target: target, Sender: target}
	switch connection.Type {
	case "gowa":
		envelope.Device = connection.Device
	case "gramrift":
		envelope.Device = connection.Profile
		if envelope.Device == "" {
			envelope.Device = "default"
		}
	case "telegram":
		envelope.Device = "telegram"
	default:
		return gateways.Message{}, errors.New("gateway does not support outbound audio")
	}
	if !connection.AllowsMessage(envelope) {
		return gateways.Message{}, errors.New("audio recipient is not permitted by gateway allowlist or policy")
	}
	return envelope, nil
}

func outboundAudioReady(ctx context.Context) bool {
	svc := services.From(ctx)
	if !svc.Features.TTSEnabled || !svc.LiveEnabled {
		return false
	}
	if _, err := speech.ConfiguredTTS(); err != nil {
		return false
	}
	for _, connection := range svc.Gateways {
		if connection.SupportsOutboundAudio() {
			return true
		}
	}
	return false
}

func audioReplyHandler(ctx context.Context, req workflow.HandlerRequest) (workflow.HandlerResult, error) {
	svc := services.From(ctx)
	if !svc.Features.TTSEnabled {
		return workflow.HandlerResult{}, nodeError("configuration", "audio replies require CHICHI_TTS_ENABLED", false, nil)
	}
	text := renderString(req, "message")
	if strings.TrimSpace(text) == "" {
		text = renderString(req, "text")
	}
	if strings.TrimSpace(text) == "" || utf8.RuneCountInString(text) > 4096 {
		return workflow.HandlerResult{}, nodeError("validation", "audio message must contain 1-4096 characters", false, nil)
	}
	gatewayID, connection, err := selectAudioGateway(ctx, stringConfig(req.Node.Config, "gateway_id"))
	if err != nil {
		return workflow.HandlerResult{}, nodeError("configuration", err.Error(), false, err)
	}
	envelope, err := outboundAudioEnvelope(connection, stringConfig(req.Node.Config, "target"))
	if err != nil {
		return workflow.HandlerResult{}, nodeError("validation", err.Error(), false, err)
	}
	if !req.Permissions.AllowExternalMutations || !req.Permissions.RequireApproval || req.ReadOnly {
		return workflow.HandlerResult{}, nodeError("permission", "outbound audio requires external mutation permission and approval", false, nil)
	}
	provider, err := speech.ConfiguredTTS()
	if err != nil {
		return workflow.HandlerResult{}, nodeError("configuration", "TTS provider is not configured", false, err)
	}
	voice := stringConfig(req.Node.Config, "voice")
	if voice == "" {
		voice = runtimeoptions.Get("CHICHI_TTS_VOICE")
	}
	if voice == "" {
		voice = "alloy"
	}
	format := strings.ToLower(stringConfig(req.Node.Config, "format"))
	if format == "" {
		format = strings.ToLower(runtimeoptions.Get("CHICHI_TTS_FORMAT"))
	}
	if format == "" {
		format = "mp3"
	}
	capability := connection.OutboundAudioCapabilities()
	if !capability.SupportsFormat(format) {
		return workflow.HandlerResult{}, nodeError("validation", "TTS format is not supported by the selected outbound-audio gateway", false, nil)
	}
	if req.DryRun {
		return workflow.HandlerResult{Output: map[string]any{
			"dry_run": true, "sent": false, "gateway_id": gatewayID,
			"channel": connection.Type, "format": format, "voice": voice,
		}}, nil
	}
	if !svc.LiveEnabled {
		return workflow.HandlerResult{}, nodeError("configuration", "live messaging is disabled", false, nil)
	}
	ctx = svc.OutboundAuthorizedContext(ctx)
	speed := configFloat(req.Node.Config, "speed", 1.0)
	callCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	output, synthErr := provider.Synthesize(callCtx, speech.TTSRequest{
		Text: text, Voice: voice, Format: format, Model: stringConfig(req.Node.Config, "model"),
		Language: stringConfig(req.Node.Config, "language"), Speed: speed,
	})
	if synthErr != nil {
		lower := strings.ToLower(synthErr.Error())
		retryable := errors.Is(synthErr, context.DeadlineExceeded) || errors.Is(callCtx.Err(), context.DeadlineExceeded) ||
			strings.Contains(lower, "unavailable") || strings.Contains(lower, "timeout")
		if retryable {
			return workflow.HandlerResult{}, nodeError("provider_error", "audio synthesis provider unavailable or timed out", true, nil)
		}
		return workflow.HandlerResult{}, nodeError("validation", "audio synthesis failed", false, nil)
	}
	attachment, err := gateways.ValidateAttachment(output.Bytes, "audio")
	if err != nil {
		return workflow.HandlerResult{}, nodeError("validation", "TTS provider returned invalid audio", false, nil)
	}
	if !capability.SupportsMIME(attachment.MIME) || int64(len(attachment.Bytes)) > capability.MaxBytes {
		return workflow.HandlerResult{}, nodeError("validation", "generated audio is not supported by the selected gateway", false, nil)
	}
	delivery := connection.SendAudio(ctx, envelope, attachment)
	outputMap := map[string]any{
		"gateway_id": gatewayID, "channel": connection.Type, "state": delivery.State,
		"remote_id": delivery.RemoteID, "sent": delivery.State == "sent",
		"provider": output.Provider, "mime": attachment.MIME, "format": output.Format,
		"bytes": len(output.Bytes), "voice": voice, "characters": utf8.RuneCountInString(text),
	}
	auditOutcome := "success"
	if delivery.State != "sent" {
		auditOutcome = "failure"
	}
	metadata := map[string]any{
		"gateway_id": gatewayID, "channel": connection.Type, "provider": output.Provider,
		"mime": attachment.MIME, "format": output.Format, "delivery_state": delivery.State,
	}
	if auditErr := observability.RecordAudit(ctx, observability.AuditEvent{
		Workspace: workspaceOf(req), Actor: workflowActor(req.WorkflowID), Action: "audio.reply.delivery",
		ResourceType: "workflow_run", ResourceID: req.RunID, Outcome: auditOutcome,
		Details: map[string]any{
			"node_id": req.Node.ID, "gateway_id": gatewayID, "channel": connection.Type,
			"provider": output.Provider, "format": output.Format, "mime": attachment.MIME,
			"bytes": len(output.Bytes), "state": delivery.State, "remote_id": delivery.RemoteID,
		},
	}); auditErr != nil {
		metadata["audit_warning"] = true
	}
	switch delivery.State {
	case "sent":
		return workflow.HandlerResult{Output: outputMap, Metadata: metadata}, nil
	case "delivery_deferred":
		return workflow.HandlerResult{Metadata: metadata}, nodeError("delivery", "audio delivery deferred by gateway rate limit", true, nil)
	case "delivery_rejected":
		return workflow.HandlerResult{Metadata: metadata}, nodeError("delivery", "audio delivery rejected by gateway or provider policy", false, nil)
	default:
		return workflow.HandlerResult{Metadata: metadata}, nodeError("delivery", "audio delivery outcome unknown; do not retry automatically", false, nil)
	}
}
