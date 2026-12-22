package agent

import (
	"app/services/gateways"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

func Transcribe(ctx context.Context, key, model string, a gateways.Attachment) (string, error) {
	if key == "" || model == "" || a.Kind != "audio" {
		return "", errors.New("transcription disabled")
	}
	ext := ""
	switch a.MIME {
	case "audio/mpeg":
		ext = "mp3"
	case "audio/ogg":
		ext = "ogg"
	case "audio/mp4":
		ext = "m4a"
	case "audio/wav", "audio/wave":
		ext = "wav"
	default:
		return "", errors.New("unsupported audio")
	}
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, e := w.CreateFormFile("file", "voice."+ext)
	if e != nil {
		return "", e
	}
	if _, e = part.Write(a.Bytes); e != nil {
		return "", e
	}
	if e = w.WriteField("model", model); e != nil {
		return "", e
	}
	if e = w.Close(); e != nil {
		return "", e
	}
	req, e := http.NewRequestWithContext(ctx, "POST", "https://api.openai.com/v1/audio/transcriptions", &body)
	if e != nil {
		return "", e
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", w.FormDataContentType())
	client := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("redirect denied") }}
	res, e := client.Do(req)
	if e != nil {
		return "", errors.New("transcription failed")
	}
	defer res.Body.Close()
	b, e := io.ReadAll(io.LimitReader(res.Body, 65537))
	if e != nil || len(b) > 65536 || res.StatusCode != 200 {
		return "", errors.New("transcription failed")
	}
	var r struct{ Text string }
	if json.Unmarshal(b, &r) != nil || strings.TrimSpace(r.Text) == "" || utf8.RuneCountInString(r.Text) > 2000 {
		return "", errors.New("invalid transcript")
	}
	return r.Text, nil
}
