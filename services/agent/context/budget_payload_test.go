package agentcontext

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestBudgetJSONReplacesBinaryAttachmentsWithBoundedCost(t *testing.T) {
	raw := make([]byte, 256*1024)
	for i := range raw {
		raw[i] = byte(i)
	}
	encoded := base64.StdEncoding.EncodeToString(raw)
	payload := map[string]any{
		"messages": []any{map[string]any{
			"role": "user",
			"content": []any{
				map[string]any{"type": "text", "text": "Please inspect this image."},
				map[string]any{"type": "image_url", "image_url": map[string]any{"url": "data:image/png;base64," + encoded}},
				map[string]any{"type": "inlineData", "inlineData": map[string]any{"mimeType": "image/png", "data": encoded}},
			},
		}},
	}
	sanitized, extra, originalBytes, err := BudgetJSON(payload)
	if err != nil {
		t.Fatal(err)
	}
	if originalBytes < len(encoded) || len(sanitized) > 2000 {
		t.Fatalf("binary payload not compacted: original=%d sanitized=%d", originalBytes, len(sanitized))
	}
	if extra <= 0 || extra > 8192 {
		t.Fatalf("attachment token allowance out of bounds: %d", extra)
	}
	text := string(sanitized)
	if strings.Contains(text, encoded[:128]) || strings.Contains(text, "data:image/png;base64,") {
		t.Fatalf("base64 bytes retained in budget payload: %s", text)
	}
	if !strings.Contains(text, "Please inspect this image.") || !strings.Contains(text, "[binary-attachment]") {
		t.Fatalf("text or bounded placeholder missing: %s", text)
	}
}

func TestBudgetJSONPreservesOrdinaryLongText(t *testing.T) {
	text := strings.Repeat("Pelanggan meminta perubahan alamat pengiriman. ", 80)
	sanitized, extra, _, err := BudgetJSON(map[string]any{"content": text, "data": text})
	if err != nil {
		t.Fatal(err)
	}
	if extra != 0 || !strings.Contains(string(sanitized), "Pelanggan meminta") {
		t.Fatalf("ordinary text was misclassified as binary: extra=%d %s", extra, sanitized[:min(120, len(sanitized))])
	}
}
