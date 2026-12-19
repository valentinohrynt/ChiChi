package webchat

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func TestOriginAndIdentityValidation(t *testing.T) {
	valid := []string{"https://example.com", "https://example.com:443/", "http://localhost:5173", "http://127.0.0.1:8080"}
	want := []string{"https://example.com", "https://example.com", "http://localhost:5173", "http://127.0.0.1:8080"}
	for i, raw := range valid {
		got, err := NormalizeOrigin(raw)
		if err != nil || got != want[i] {
			t.Fatalf("origin %q -> %q %v", raw, got, err)
		}
	}
	for _, raw := range []string{"", "http://example.com", "https://user:pass@example.com", "https://example.com/path", "javascript:alert(1)", "null"} {
		if _, err := NormalizeOrigin(raw); err == nil {
			t.Fatalf("invalid origin accepted: %q", raw)
		}
	}
	secret := strings.Repeat("s", 32)
	sig := SignIdentity(secret, "user-1", "visitor-1")
	if sig == "" || SignIdentity(secret, "user-2", "visitor-1") == sig || SignIdentity(secret, "user-1", "visitor-2") == sig {
		t.Fatal("identity signature not bound to subject and visitor")
	}
	cfg := Config{Workspace: "ws", AllowedOrigins: []string{"https://example.com"}, IdentitySecret: secret, SessionTTL: time.Hour}
	if !cfg.allowsOrigin("https://example.com/") || cfg.allowsOrigin("https://evil.com") {
		t.Fatal("origin allowlist mismatch")
	}
}

func TestAttachmentValidation(t *testing.T) {
	png1x1, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=")
	valid, err := ValidateAttachmentInput(&AttachmentInput{Name: "../a\r\n.png", Kind: "image", DataBase64: base64.StdEncoding.EncodeToString(png1x1)})
	if err != nil || valid.Kind != "image" || strings.ContainsAny(valid.Name, "/\\\r\n") {
		t.Fatalf("valid attachment: %#v %v", valid, err)
	}
	if _, err := ValidateAttachmentInput(&AttachmentInput{Name: "bad.exe", Kind: "document", DataBase64: base64.StdEncoding.EncodeToString([]byte("not a pdf"))}); err == nil {
		t.Fatal("invalid attachment accepted")
	}
	if _, err := ValidateAttachmentInput(&AttachmentInput{Name: "x", Kind: "video", DataBase64: "AAAA"}); err == nil {
		t.Fatal("unsupported attachment kind accepted")
	}
}
