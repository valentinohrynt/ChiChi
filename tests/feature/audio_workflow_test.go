package feature_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"app/services/observability"
	"app/services/workflow"
	"app/services/workflowapp"
	"app/tests"

	"go.laravel.com/laraveltest"
)

var sampleMP3 = append([]byte("ID3\x04\x00\x00\x00\x00\x00\x00"), bytes.Repeat([]byte{0xff, 0xfb, 0x90, 0x00}, 64)...)

func writeAudioGatewayConfig(t *testing.T, directory, url, target string, outboundAudio bool) string {
	t.Helper()
	path := filepath.Join(directory, "gateways.json")
	config := map[string]any{
		"wa-main": map[string]any{
			"type": "gowa", "enabled": true, "url": url, "account": "628123456789",
			"device": "device-1", "auth": "none", "secret": strings.Repeat("s", 40),
			"allowed": []string{target}, "outbound_audio": outboundAudio,
		},
	}
	raw, _ := json.Marshal(config)
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func audioWorkflowDefinition(gatewayTarget string) workflow.Definition {
	return workflow.Definition{
		SchemaVersion: workflow.SchemaVersion, ID: "wf-audio-reply", Workspace: "default", Name: "Audio Reply",
		Trigger: workflow.Trigger{Type: "incoming_message"},
		Nodes: []workflow.Node{
			{ID: "start", Type: "incoming_message"},
			{ID: "approve", Type: "human_approval", Config: map[string]any{"prompt": "Send the audio reply?"}},
			{ID: "audio", Type: "send_audio", Config: map[string]any{
				"gateway_id": "wa-main", "target": gatewayTarget,
				"message": "Hello {{name}}", "voice": "alloy", "format": "mp3",
			}},
			{ID: "end", Type: "end"},
		},
		Edges: []workflow.Edge{
			{From: "start", To: "approve"},
			{From: "approve", FromPort: "approved", To: "audio"},
			{From: "audio", To: "end"},
		},
		Permissions: workflow.Permissions{AllowExternalMutations: true, RequireApproval: true},
		Limits:      workflow.Limits{MaxSteps: 20, MaxParallel: 2, MaxDurationMS: 30000},
	}
}

func TestAudioWorkflowReplyIsCapabilityGatedAndIdempotent(t *testing.T) {
	target := "628123456789@s.whatsapp.net"
	var ttsCalls, gatewayCalls atomic.Int64
	var receivedPhone, receivedPTT, receivedBytes atomic.Value
	tts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ttsCalls.Add(1)
		if r.URL.Path != "/audio/speech" || r.Header.Get("Authorization") != "Bearer tts-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var request map[string]any
		if json.NewDecoder(r.Body).Decode(&request) != nil || request["input"] != "Hello Customer" || request["response_format"] != "mp3" {
			w.WriteHeader(http.StatusUnprocessableEntity)
			return
		}
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = w.Write(sampleMP3)
	}))
	defer tts.Close()
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gatewayCalls.Add(1)
		if r.URL.Path != "/send/audio" || r.Method != http.MethodPost {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if err := r.ParseMultipartForm(8 * 1024 * 1024); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		receivedPhone.Store(r.FormValue("phone"))
		receivedPTT.Store(r.FormValue("ptt"))
		file, _, err := r.FormFile("audio")
		if err == nil {
			raw, _ := io.ReadAll(file)
			file.Close()
			receivedBytes.Store(raw)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"code":"SUCCESS","results":{"message_id":"wamid-audio-1"}}`)
	}))
	defer gateway.Close()
	dir := t.TempDir()
	gatewayFile := writeAudioGatewayConfig(t, dir, gateway.URL, target, true)
	client := tests.New(t, laraveltest.Env(map[string]string{
		"CHICHI_WORKFLOW_STUDIO_ENABLED": "true", "CHICHI_TTS_ENABLED": "true", "CHICHI_TTS_LOCAL": "true",
		"CHICHI_TTS_BASE_URL": tts.URL, "CHICHI_TTS_API_KEY": "tts-key", "CHICHI_TTS_MODEL": "gpt-4o-mini-tts",
		"CHICHI_TTS_VOICE": "alloy", "CHICHI_TTS_FORMAT": "mp3", "CHICHI_GO_LIVE": "true",
		"CHICHI_OPENTELEMETRY_ENABLED": "true", "CHICHI_GATEWAYS_FILE": gatewayFile,
	}))
	ctx := client.Context()
	registry := workflow.BuiltinRegistry()
	engine := newWorkflowTestEngine()
	def := audioWorkflowDefinition(target)
	engine.DefinitionResolver = func(context.Context, string, int) (workflow.Definition, error) {
		return def, nil
	}
	if err := workflow.ValidateDefinition(def, registry); err != nil {
		t.Fatal(err)
	}
	status := workflowapp.ExecutionStatusContext(ctx, engine, registry)
	if status["send_audio"] != "executable" {
		t.Fatalf("configured send_audio status = %s", status["send_audio"])
	}
	if err := workflowapp.ValidateExecutableContext(ctx, def, engine, registry); err != nil {
		t.Fatalf("configured audio workflow rejected: %v", err)
	}
	result, err := engine.Run(ctx, def, map[string]any{"name": "Customer"}, workflow.RunOptions{IdempotencyKey: "audio-run-1"})
	if err != nil || result.Status != workflow.StatusWaitingApproval || ttsCalls.Load() != 0 || gatewayCalls.Load() != 0 {
		t.Fatalf("approval gate: %v %#v tts=%d gateway=%d", err, result, ttsCalls.Load(), gatewayCalls.Load())
	}
	result, err = engine.Resume(ctx, result.RunID, "approved", "operator")
	if err != nil || result.Status != workflow.StatusCompleted || ttsCalls.Load() != 1 || gatewayCalls.Load() != 1 {
		t.Fatalf("approved audio resume: %v %#v tts=%d gateway=%d", err, result, ttsCalls.Load(), gatewayCalls.Load())
	}
	if receivedPhone.Load() != target || receivedPTT.Load() != "false" {
		t.Fatalf("gateway audio envelope: phone=%v ptt=%v", receivedPhone.Load(), receivedPTT.Load())
	}
	if got, ok := receivedBytes.Load().([]byte); !ok || !bytes.Equal(got, sampleMP3) {
		t.Fatalf("gateway received audio bytes mismatch: %d", len(got))
	}
	events, err := workflow.NewDBStore().ListEvents(ctx, result.RunID)
	if err != nil {
		t.Fatal(err)
	}
	audioSent := false
	for _, event := range events {
		if event.NodeID == "audio" && event.Kind == "node_completed" {
			if output, ok := event.Data["output"].(map[string]any); ok && output["sent"] == true && output["remote_id"] == "wamid-audio-1" {
				audioSent = true
			}
		}
	}
	if !audioSent {
		t.Fatalf("audio node success event missing: %#v", events)
	}
	traces, err := observability.ListRunTrace(ctx, "default", result.RunID)
	if err != nil {
		t.Fatal(err)
	}
	foundGateway := false
	for _, trace := range traces {
		if trace.Kind == "gateway" && trace.Name == "send_audio" {
			foundGateway = true
			raw, _ := json.Marshal(trace)
			if strings.Contains(string(raw), "Hello Customer") {
				t.Fatalf("customer message content leaked into trace: %s", raw)
			}
		}
	}
	if !foundGateway {
		t.Fatalf("automatic audio gateway span missing: %#v", traces)
	}
	audit, err := observability.ListAudit(ctx, observability.AuditFilter{Workspace: "default", Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	audited := false
	for _, event := range audit {
		if event.Action == "audio.reply.delivery" && event.Outcome == "success" {
			audited = true
		}
	}
	if !audited {
		t.Fatalf("audio delivery audit missing: %#v", audit)
	}
	again, err := engine.Run(ctx, def, map[string]any{"name": "Customer"}, workflow.RunOptions{IdempotencyKey: "audio-run-1"})
	if err != nil || again.RunID != result.RunID || ttsCalls.Load() != 1 || gatewayCalls.Load() != 1 {
		t.Fatalf("audio replay duplicated work: %v %#v tts=%d gateway=%d", err, again, ttsCalls.Load(), gatewayCalls.Load())
	}
}

func TestSendAudioRejectsUnsupportedGatewayAndInvalidProviderOutput(t *testing.T) {
	target := "628123456789@s.whatsapp.net"
	var ttsCalls, gatewayCalls atomic.Int64
	tts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ttsCalls.Add(1)
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "<html>not audio</html>")
	}))
	defer tts.Close()
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gatewayCalls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer gateway.Close()
	def := audioWorkflowDefinition(target)
	t.Run("unsupported gateway", func(t *testing.T) {
		// Gateway does not declare outbound_audio: publication and execution must reject.
		gatewayFile := writeAudioGatewayConfig(t, t.TempDir(), gateway.URL, target, false)
		client := tests.New(t, laraveltest.Env(map[string]string{
			"CHICHI_WORKFLOW_STUDIO_ENABLED": "true", "CHICHI_TTS_ENABLED": "true", "CHICHI_TTS_LOCAL": "true",
			"CHICHI_TTS_BASE_URL": tts.URL, "CHICHI_TTS_API_KEY": "tts-key", "CHICHI_GO_LIVE": "true",
			"CHICHI_GATEWAYS_FILE": gatewayFile,
		}))
		ctx := client.Context()
		registry := workflow.BuiltinRegistry()
		engine := newWorkflowTestEngine()
		engine.DefinitionResolver = func(context.Context, string, int) (workflow.Definition, error) {
			return def, nil
		}
		if got := workflowapp.ExecutionStatusContext(ctx, engine, registry)["send_audio"]; got != "requires_integration" {
			t.Fatalf("unsupported gateway status = %s", got)
		}
		if err := workflowapp.ValidateExecutableContext(ctx, def, engine, registry); err == nil {
			t.Fatal("workflow with unsupported audio gateway was publishable")
		}
		result, err := engine.Run(ctx, def, map[string]any{"name": "Customer"}, workflow.RunOptions{IdempotencyKey: "audio-unsupported"})
		if err != nil || result.Status != workflow.StatusWaitingApproval {
			t.Fatalf("unsupported audio approval flow: %v %#v", err, result)
		}
		result, err = engine.Resume(ctx, result.RunID, "approved", "operator")
		if err != nil || result.Status != workflow.StatusFailed || ttsCalls.Load() != 0 || gatewayCalls.Load() != 0 {
			t.Fatalf("unsupported gateway execution: %v %#v tts=%d gateway=%d", err, result, ttsCalls.Load(), gatewayCalls.Load())
		}
	})
	t.Run("invalid provider output", func(t *testing.T) {
		// Configure an outbound-capable gateway and an invalid TTS response.
		enabledClient := tests.New(t, laraveltest.Env(map[string]string{
			"CHICHI_WORKFLOW_STUDIO_ENABLED": "true", "CHICHI_TTS_ENABLED": "true", "CHICHI_TTS_LOCAL": "true",
			"CHICHI_TTS_BASE_URL": tts.URL, "CHICHI_TTS_API_KEY": "tts-key", "CHICHI_GO_LIVE": "true",
			"CHICHI_GATEWAYS_FILE": writeAudioGatewayConfig(t, t.TempDir(), gateway.URL, target, true),
		}))
		enabledCtx := enabledClient.Context()
		enabledEngine := newWorkflowTestEngine()
		enabledEngine.DefinitionResolver = func(context.Context, string, int) (workflow.Definition, error) {
			return def, nil
		}
		result, err := enabledEngine.Run(enabledCtx, def, map[string]any{"name": "Customer"}, workflow.RunOptions{IdempotencyKey: "audio-invalid-output"})
		if err != nil || result.Status != workflow.StatusWaitingApproval {
			t.Fatalf("invalid output approval flow: %v %#v", err, result)
		}
		result, err = enabledEngine.Resume(enabledCtx, result.RunID, "approved", "operator")
		if err != nil || result.Status != workflow.StatusFailed || ttsCalls.Load() != 1 || gatewayCalls.Load() != 0 {
			t.Fatalf("invalid TTS output handling: %v %#v tts=%d gateway=%d", err, result, ttsCalls.Load(), gatewayCalls.Load())
		}
	})
}
