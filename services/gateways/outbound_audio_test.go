package gateways

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

var sampleAudioMP3 = append([]byte("ID3\x04\x00\x00\x00\x00\x00\x00"), make([]byte, 256)...)

func outboundAudioConnection() Connection {
	return Connection{
		Type: "gowa", Enabled: true, URL: "http://127.0.0.1:3000", Account: "628123456789",
		Device: "device-1", Auth: "none", Secret: strings.Repeat("s", 40),
		Allowed: []string{"628123456789@s.whatsapp.net"}, OutboundAudio: true,
	}
}

func TestOutboundAudioCapabilitiesAndValidation(t *testing.T) {
	gowa := outboundAudioConnection()
	if err := gowa.Validate("wa"); err != nil {
		t.Fatal(err)
	}
	caps := gowa.OutboundAudioCapabilities()
	if !caps.Supported || !caps.SupportsFormat("mp3") || !caps.SupportsMIME("audio/mpeg") || caps.MaxBytes <= 0 {
		t.Fatalf("gowa audio capabilities: %#v", caps)
	}
	off := gowa
	off.OutboundAudio = false
	if off.SupportsOutboundAudio() || off.OutboundAudioCapabilities().Supported {
		t.Fatal("gateway without outbound_audio reported audio support")
	}
	telegram := Connection{
		Type: "telegram", Enabled: true, Account: "bot", Token: testTelegramToken,
		Secret: testTelegramSecret, Allowed: []string{"1001"}, OutboundAudio: true,
	}
	if err := telegram.Validate("tg"); err != nil || !telegram.SupportsOutboundAudio() || telegram.OutboundAudioCapabilities().MaxBytes <= gowa.OutboundAudioCapabilities().MaxBytes {
		t.Fatalf("telegram audio capabilities: %v %#v", err, telegram.OutboundAudioCapabilities())
	}
	gramrift := Connection{
		Type: "gramrift", Enabled: true, URL: "https://api.example.com", Account: "123",
		Profile: "default", Auth: "bearer", Token: "token", Secret: strings.Repeat("g", 40),
		Allowed: []string{"456"}, OutboundAudio: true,
	}
	if err := gramrift.Validate("ig"); err == nil {
		t.Fatal("GramRift outbound audio without experimental media accepted")
	}
	gramrift.ExperimentalMedia = true
	if err := gramrift.Validate("ig"); err != nil || !gramrift.SupportsOutboundAudio() {
		t.Fatalf("GramRift experimental audio: %v %#v", err, gramrift.OutboundAudioCapabilities())
	}
	for _, kind := range []string{"email", "generic"} {
		c := Connection{Type: kind, Enabled: true, URL: "https://example.com", Account: "acc",
			Secret: strings.Repeat("x", 40), OutboundAudio: true}
		if err := c.Validate("x"); err == nil {
			t.Fatalf("%s gateway accepted outbound_audio", kind)
		}
	}
}

func TestSendAudioRejectsInvalidOrUnsupportedInputsBeforeNetwork(t *testing.T) {
	c := outboundAudioConnection()
	m := Message{
		Account: c.Account, Device: c.Device, Chat: "628123456789@s.whatsapp.net",
		Target: "628123456789@s.whatsapp.net", Sender: "628123456789@s.whatsapp.net",
	}
	if got := c.SendAudio(context.Background(), m, Attachment{Bytes: []byte("<html>no</html>"), Kind: "audio"}); got.State != "delivery_rejected" {
		t.Fatalf("invalid audio accepted: %#v", got)
	}
	disabled := c
	disabled.Enabled = false
	if got := disabled.SendAudio(context.Background(), m, Attachment{Bytes: sampleAudioMP3, MIME: "audio/mpeg", Kind: "audio"}); got.State != "delivery_rejected" {
		t.Fatalf("disabled gateway accepted audio: %#v", got)
	}
	outside := m
	outside.Target, outside.Chat, outside.Sender = "628999999999@s.whatsapp.net", "628999999999@s.whatsapp.net", "628999999999@s.whatsapp.net"
	if got := c.SendAudio(context.Background(), outside, Attachment{Bytes: sampleAudioMP3, MIME: "audio/mpeg", Kind: "audio"}); got.State != "delivery_rejected" {
		t.Fatalf("non-allowlisted recipient accepted audio: %#v", got)
	}
}

func TestTelegramSendAudioUsesVoiceAndClassifiesDelivery(t *testing.T) {
	c := Connection{
		Type: "telegram", Enabled: true, Account: "bot", Token: testTelegramToken,
		Secret: testTelegramSecret, Allowed: []string{"1001"}, OutboundAudio: true,
	}
	if err := c.Validate("tg"); err != nil {
		t.Fatal(err)
	}
	m := Message{Account: "bot", Device: "telegram", Chat: "1001", Target: "1001", Sender: "1001", ID: "55"}
	old := telegramTransport
	t.Cleanup(func() { telegramTransport = old })
	var path, field, chatID string
	var uploaded []byte
	telegramTransport = telegramMockTransport(func(r *http.Request) (*http.Response, error) {
		path = r.URL.Path
		if err := r.ParseMultipartForm(2 << 20); err != nil {
			t.Fatalf("multipart audio request: %v", err)
		}
		defer r.MultipartForm.RemoveAll()
		chatID = r.FormValue("chat_id")
		for _, candidate := range []string{"audio", "voice"} {
			if file, _, err := r.FormFile(candidate); err == nil {
				field = candidate
				uploaded, _ = io.ReadAll(file)
				file.Close()
			}
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"ok":true,"result":{"message_id":99}}`)), Header: make(http.Header)}, nil
	})
	result := c.SendAudio(context.Background(), m, Attachment{Bytes: sampleAudioMP3, MIME: "audio/mpeg", Kind: "audio"})
	if result.State != "sent" || result.RemoteID != "99" || !strings.HasSuffix(path, "/sendAudio") || field != "audio" || chatID != "1001" || string(uploaded) != string(sampleAudioMP3) {
		t.Fatalf("telegram audio send: %#v path=%s field=%s chat=%s bytes=%d", result, path, field, chatID, len(uploaded))
	}
	for status, want := range map[int]string{429: "delivery_deferred", 400: "delivery_rejected", 500: "delivery_unknown"} {
		telegramTransport = telegramMockTransport(func(*http.Request) (*http.Response, error) {
			body, _ := json.Marshal(map[string]any{"ok": false, "description": "error"})
			return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(string(body))), Header: make(http.Header)}, nil
		})
		if got := c.SendAudio(context.Background(), m, Attachment{Bytes: sampleAudioMP3, MIME: "audio/mpeg", Kind: "audio"}); got.State != want {
			t.Fatalf("telegram status %d: got %s want %s", status, got.State, want)
		}
	}
}
