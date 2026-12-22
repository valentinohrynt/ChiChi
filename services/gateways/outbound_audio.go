package gateways

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strconv"
	"strings"
	"time"
)

// OutboundAudioCapability is the explicit capability contract for automated
// audio replies. A gateway that does not declare outbound_audio (or whose
// provider mode does not support it) must never be treated as audio-capable.
type OutboundAudioCapability struct {
	Supported bool     `json:"supported"`
	MIMEs     []string `json:"mimes,omitempty"`
	Formats   []string `json:"formats,omitempty"`
	MaxBytes  int64    `json:"max_bytes,omitempty"`
}

func (c OutboundAudioCapability) SupportsMIME(mime string) bool {
	if !c.Supported || c.MaxBytes <= 0 {
		return false
	}
	mime = strings.ToLower(strings.TrimSpace(strings.Split(mime, ";")[0]))
	for _, allowed := range c.MIMEs {
		if allowed == mime {
			return true
		}
	}
	return false
}

func (c OutboundAudioCapability) SupportsFormat(format string) bool {
	if !c.Supported {
		return false
	}
	format = strings.ToLower(strings.TrimSpace(format))
	for _, allowed := range c.Formats {
		if allowed == format {
			return true
		}
	}
	return false
}

// OutboundAudioCapabilities reports real outbound audio support based on
// gateway type and explicit opt-in configuration.
func (c Connection) OutboundAudioCapabilities() OutboundAudioCapability {
	if !c.Enabled || !c.OutboundAudio {
		return OutboundAudioCapability{}
	}
	base := OutboundAudioCapability{
		Supported: true,
		MIMEs:     []string{"audio/mpeg", "audio/ogg", "audio/wav", "audio/wave", "audio/mp4"},
		Formats:   []string{"mp3", "opus", "wav"},
		MaxBytes:  4 * 1024 * 1024,
	}
	switch c.Type {
	case "gowa":
		return base
	case "gramrift":
		if !c.ExperimentalMedia {
			return OutboundAudioCapability{}
		}
		return base
	case "telegram":
		base.MaxBytes = 16 * 1024 * 1024
		return base
	default:
		return OutboundAudioCapability{}
	}
}

func (c Connection) SupportsOutboundAudio() bool {
	return c.OutboundAudioCapabilities().Supported
}

// SendAudio delivers one validated audio attachment through a gateway that
// explicitly supports outbound audio. Unsupported gateways fail safely as
// delivery_rejected and are never reported as sent.
func (c Connection) SendAudio(ctx context.Context, m Message, raw Attachment) Delivery {
	reject := Delivery{State: "delivery_rejected"}
	if !OutboundAuthorized(ctx) {
		blockedOutbound(ctx, "SendAudio")
		return reject
	}
	if !c.SupportsOutboundAudio() || !c.AllowsMessage(m) {
		return reject
	}
	audio, err := ValidateAttachment(raw.Bytes, "audio")
	if err != nil {
		return reject
	}
	capability := c.OutboundAudioCapabilities()
	if !capability.SupportsMIME(audio.MIME) || int64(len(audio.Bytes)) > capability.MaxBytes {
		return reject
	}
	if c.Type == "telegram" {
		return c.sendTelegramAudio(ctx, m, audio)
	}
	return c.SendMedia(ctx, m, audio)
}

func audioExtension(mime string) string {
	switch strings.ToLower(strings.TrimSpace(strings.Split(mime, ";")[0])) {
	case "audio/mpeg":
		return "mp3"
	case "audio/ogg":
		return "ogg"
	case "audio/mp4":
		return "m4a"
	case "audio/wav", "audio/wave":
		return "wav"
	default:
		return ""
	}
}

func (c Connection) sendTelegramAudio(ctx context.Context, m Message, audio Attachment) Delivery {
	rejected := Delivery{State: "delivery_rejected"}
	unknown := Delivery{State: "delivery_unknown"}
	chatID, err := strconv.ParseInt(m.Target, 10, 64)
	if err != nil || chatID <= 0 || !numeric.MatchString(m.Target) {
		return rejected
	}
	ext := audioExtension(audio.MIME)
	if ext == "" {
		return rejected
	}
	method, field := "sendAudio", "audio"
	if audio.MIME == "audio/ogg" {
		method, field = "sendVoice", "voice"
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.WriteField("chat_id", strconv.FormatInt(chatID, 10)); err != nil {
		return rejected
	}
	if reply, err := strconv.ParseInt(m.ID, 10, 64); err == nil && reply > 0 {
		if err := writer.WriteField("reply_to_message_id", strconv.FormatInt(reply, 10)); err != nil {
			return rejected
		}
	}
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", fmt.Sprintf(`form-data; name=%q; filename="reply.%s"`, field, ext))
	header.Set("Content-Type", audio.MIME)
	part, err := writer.CreatePart(header)
	if err != nil {
		return rejected
	}
	if _, err := part.Write(audio.Bytes); err != nil {
		return rejected
	}
	if err := writer.Close(); err != nil {
		return rejected
	}
	callCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(callCtx, http.MethodPost, c.telegramEndpoint(method), &body)
	if err != nil {
		return rejected
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Accept", "application/json")
	res, err := telegramClient(20 * time.Second).Do(req)
	if err != nil {
		return unknown
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 65537))
	if err != nil || len(raw) > 65536 {
		return unknown
	}
	if res.StatusCode == http.StatusTooManyRequests {
		return Delivery{State: "delivery_deferred"}
	}
	var parsed struct {
		OK     bool `json:"ok"`
		Result struct {
			MessageID int64 `json:"message_id"`
		} `json:"result"`
	}
	if json.Unmarshal(raw, &parsed) != nil {
		if res.StatusCode >= 400 && res.StatusCode < 500 && res.StatusCode != http.StatusRequestTimeout {
			return rejected
		}
		return unknown
	}
	if res.StatusCode == http.StatusOK && parsed.OK && parsed.Result.MessageID > 0 {
		return Delivery{State: "sent", RemoteID: strconv.FormatInt(parsed.Result.MessageID, 10)}
	}
	if res.StatusCode >= 400 && res.StatusCode < 500 {
		return rejected
	}
	return unknown
}
