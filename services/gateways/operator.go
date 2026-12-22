package gateways

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strings"
)

func (c Connection) CanSendMedia() bool {
	return c.Enabled && c.OperatorMedia && (c.Type == "gowa" || c.Type == "gramrift" && c.ExperimentalMedia)
}
func (c Connection) SendMedia(ctx context.Context, m Message, a Attachment) Delivery {
	reject := Delivery{State: "delivery_rejected"}
	unknown := Delivery{State: "delivery_unknown"}
	if !OutboundAuthorized(ctx) {
		blockedOutbound(ctx, "SendMedia")
		return reject
	}
	allowed := c.CanSendMedia() || (a.Kind == "audio" && c.SupportsOutboundAudio())
	if c.Type == "telegram" || !allowed || !c.AllowsMessage(m) || len(a.Bytes) > 4*1024*1024 {
		return reject
	}
	a, e := ValidateAttachment(a.Bytes, a.Kind)
	if e != nil || a.Kind == "document" {
		return reject
	}
	ext := map[string]string{"image/jpeg": "jpg", "image/png": "png", "image/webp": "webp", "audio/mpeg": "mp3", "audio/ogg": "ogg", "audio/mp4": "m4a", "audio/wave": "wav", "audio/wav": "wav", "video/mp4": "mp4"}[a.MIME]
	if ext == "" {
		return reject
	}
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	fields := map[string]string{}
	endpoint := "/send/" + a.Kind
	field := a.Kind
	if c.Type == "gowa" {
		fields["phone"] = m.Target
		fields["reply_message_id"] = m.ID
		if a.Kind == "audio" {
			fields["ptt"] = "false"
		}
		if a.Kind == "video" {
			fields["hd"] = "false"
			fields["compress"] = "false"
		}
	} else {
		endpoint = "/send/media"
		field = "file"
		fields["thread_fbid"] = m.Chat
		fields["voice"] = "false"
		if strings.HasPrefix(m.ID, "mid.") {
			fields["reply_to_message_id"] = m.ID
		}
	}
	for k, v := range fields {
		if w.WriteField(k, v) != nil {
			return reject
		}
	}
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", "form-data; name=\""+field+"\"; filename=\"attachment."+ext+"\"")
	h.Set("Content-Type", a.MIME)
	part, e := w.CreatePart(h)
	if e != nil {
		return reject
	}
	if _, e = part.Write(a.Bytes); e != nil {
		return reject
	}
	if w.Close() != nil {
		return reject
	}
	r, e := c.request(ctx, m, "POST", endpoint, &b, w.FormDataContentType())
	if e != nil {
		return unknown
	}
	defer r.Body.Close()
	raw, e := io.ReadAll(io.LimitReader(r.Body, 65537))
	if e != nil || len(raw) > 65536 {
		return unknown
	}
	var out struct {
		Code      string
		MessageID string `json:"message_id"`
		Results   struct {
			MessageID string `json:"message_id"`
		}
	}
	if json.Unmarshal(raw, &out) != nil {
		return unknown
	}
	id := out.MessageID
	ok := true
	if c.Type == "gowa" {
		id = out.Results.MessageID
		ok = out.Code == "SUCCESS"
	}
	if r.StatusCode == http.StatusOK && ok && ValidRemoteID(id) {
		return Delivery{State: "sent", RemoteID: id}
	}
	if id != "" {
		return unknown
	}
	switch r.StatusCode {
	case 400, 401, 403, 404, 405, 409, 413, 415, 422:
		return reject
	case 429:
		return Delivery{State: "delivery_deferred"}
	}
	return unknown
}
func (c Connection) OperatorAction(ctx context.Context, m Message, action, value string) bool {
	if !OutboundAuthorized(ctx) {
		blockedOutbound(ctx, "OperatorAction")
		return false
	}
	if c.Type != "gowa" || !c.OperatorActions || !c.AllowsMessage(m) {
		return false
	}
	endpoint := ""
	body := map[string]string{"phone": m.Chat}
	switch action {
	case "read":
		endpoint = "/message/" + url.PathEscape(m.ID) + "/read"
	case "reaction":
		if value != "" && value != "👍" && value != "❤️" && value != "🙏" && value != "✅" {
			return false
		}
		endpoint = "/message/" + url.PathEscape(m.ID) + "/reaction"
		body["emoji"] = value
	case "typing":
		if value != "start" && value != "stop" {
			return false
		}
		endpoint = "/send/chat-presence"
		body["action"] = value
	default:
		return false
	}
	raw, _ := json.Marshal(body)
	res, e := c.request(ctx, m, "POST", endpoint, bytes.NewReader(raw), "application/json")
	if e != nil {
		return false
	}
	result, e := readBounded(res, 65536)
	var out struct{ Code string }
	return e == nil && json.Unmarshal(result, &out) == nil && out.Code == "SUCCESS"
}
