package agentcontext

import (
	"encoding/json"
	"strings"
)

// BudgetJSON encodes a JSON-compatible payload for token/byte budget checks.
// Binary attachment fields (data URIs, inline base64 images/files) are replaced
// with a bounded placeholder so raw image bytes do not masquerade as text
// tokens. A conservative token allowance is returned separately for each
// attachment. The original serialized byte count is also returned so callers
// can enforce a hard transport ceiling.
func BudgetJSON(value any) (sanitized []byte, extraTokens int, originalBytes int, err error) {
	original, err := json.Marshal(value)
	if err != nil {
		return nil, 0, 0, err
	}
	originalBytes = len(original)
	var generic any
	if err := json.Unmarshal(original, &generic); err != nil {
		return original, 0, originalBytes, nil
	}
	cleaned, extra := stripBinaryPayload(generic, "")
	out, err := json.Marshal(cleaned)
	if err != nil {
		return nil, 0, originalBytes, err
	}
	return out, extra, originalBytes, nil
}

func stripBinaryPayload(value any, key string) (any, int) {
	switch typed := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(typed))
		_, hasMIME := typed["mimeType"]
		if !hasMIME {
			_, hasMIME = typed["mime_type"]
		}
		_, hasMIMEType := typed["MIMEType"]
		hasMIME = hasMIME || hasMIMEType
		total := 0
		for childKey, child := range typed {
			lower := strings.ToLower(childKey)
			if text, isString := child.(string); isString && isBinaryValue(lower, text, hasMIME) {
				out[childKey] = "[binary-attachment]"
				total += attachmentTokens(text)
				continue
			}
			if lower == "image_url" || lower == "file_data" || lower == "filedata" {
				if childMap, ok := child.(map[string]any); ok {
					if url, ok := childMap["url"].(string); ok &&
						strings.HasPrefix(strings.ToLower(url), "data:") && strings.Contains(strings.ToLower(url), ";base64,") {
						out[childKey] = map[string]any{"url": "[binary-attachment]"}
						total += 1024
						continue
					}
				}
			}
			cleaned, extra := stripBinaryPayload(child, lower)
			out[childKey] = cleaned
			total += extra
		}
		return out, total
	case []any:
		out := make([]any, len(typed))
		total := 0
		for i, item := range typed {
			cleaned, extra := stripBinaryPayload(item, key)
			out[i] = cleaned
			total += extra
		}
		return out, total
	case string:
		lower := strings.ToLower(typed)
		if strings.HasPrefix(lower, "data:") && strings.Contains(lower, ";base64,") {
			return "[binary-attachment]", attachmentTokens(typed)
		}
		if isBinaryValue(key, typed, false) {
			return "[binary-attachment]", attachmentTokens(typed)
		}
		return typed, 0
	default:
		return typed, 0
	}
}

func isBinaryValue(key, value string, hasMIME bool) bool {
	if len(value) < 256 {
		return false
	}
	lower := strings.ToLower(value)
	if strings.HasPrefix(lower, "data:") && strings.Contains(lower, ";base64,") {
		return true
	}
	switch strings.ToLower(key) {
	case "base64", "image_base64", "file_data", "filedata", "data":
		if key == "data" && !hasMIME {
			return false
		}
		return true
	case "url":
		return strings.HasPrefix(lower, "data:") && strings.Contains(lower, ";base64,")
	default:
		return false
	}
}

func attachmentTokens(value string) int {
	size := len(value)
	if index := strings.Index(strings.ToLower(value), ";base64,"); index >= 0 {
		size = len(value) - index - len(";base64,")
	}
	decoded := size * 3 / 4
	tokens := decoded / 2048
	if tokens < 256 {
		tokens = 256
	}
	if tokens > 4096 {
		tokens = 4096
	}
	return tokens
}
