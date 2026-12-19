package gateways

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

func telegramBase(c Connection) string {
	if c.URL != "" {
		return strings.TrimRight(c.URL, "/")
	}
	return "https://api.telegram.org"
}

// VerifyTelegramSecret validates the webhook secret token header using a
// constant-time comparison.
func VerifyTelegramSecret(c Connection, header string) bool {
	if c.Type != "telegram" || len(c.Secret) < 32 || len(header) == 0 || len(header) > len(c.Secret)+8 {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(header), []byte(c.Secret)) == 1
}

type telegramUpdate struct {
	UpdateID int64 `json:"update_id"`
	Message  *struct {
		MessageID int64 `json:"message_id"`
		From      *struct {
			ID    int64 `json:"id"`
			IsBot bool  `json:"is_bot"`
		} `json:"from"`
		Chat struct {
			ID   int64  `json:"id"`
			Type string `json:"type"`
		} `json:"chat"`
		Date    int64  `json:"date"`
		Text    string `json:"text"`
		Caption string `json:"caption"`
		Photo   []struct {
			FileID string `json:"file_id"`
		} `json:"photo"`
		Document *struct {
			FileID   string `json:"file_id"`
			MimeType string `json:"mime_type"`
			FileName string `json:"file_name"`
		} `json:"document"`
		Audio *struct {
			FileID   string `json:"file_id"`
			MimeType string `json:"mime_type"`
		} `json:"audio"`
		Voice *struct {
			FileID   string `json:"file_id"`
			MimeType string `json:"mime_type"`
		} `json:"voice"`
		Video          json.RawMessage `json:"video"`
		VideoNote      json.RawMessage `json:"video_note"`
		Sticker        json.RawMessage `json:"sticker"`
		Animation      json.RawMessage `json:"animation"`
		ReplyToMessage *struct {
			MessageID int64 `json:"message_id"`
		} `json:"reply_to_message"`
	} `json:"message"`
}

func validTelegramFileID(id string) bool {
	if id == "" || len(id) > 256 {
		return false
	}
	for _, r := range id {
		if r <= 0x20 || r >= 0x7f {
			return false
		}
	}
	return true
}

// NormalizeTelegramUpdate converts a Telegram Bot API update into the
// existing inbox Message contract. Only fresh private direct messages from
// allowlisted users are accepted; bots, groups, channels and unsupported media
// are ignored.
func NormalizeTelegramUpdate(c Connection, raw []byte) (Message, error) {
	var m Message
	if c.Type != "telegram" || !c.Enabled || len(raw) == 0 || len(raw) > 65536 || !utf8.Valid(raw) {
		return m, errors.New("event not accepted")
	}
	var update telegramUpdate
	if json.Unmarshal(raw, &update) != nil || update.Message == nil {
		return m, errors.New("invalid Telegram update")
	}
	msg := update.Message
	if msg.From == nil || msg.From.IsBot || msg.Chat.Type != "private" || msg.From.ID <= 0 || msg.Chat.ID != msg.From.ID || msg.MessageID <= 0 {
		return m, errors.New("not a private direct user message")
	}
	if len(msg.Video) > 0 && string(msg.Video) != "null" || len(msg.VideoNote) > 0 && string(msg.VideoNote) != "null" ||
		len(msg.Sticker) > 0 && string(msg.Sticker) != "null" || len(msg.Animation) > 0 && string(msg.Animation) != "null" {
		return m, errors.New("unsupported Telegram media")
	}
	kind, attachment := "", ""
	mediaCount := 0
	if len(msg.Photo) > 0 {
		mediaCount++
		kind, attachment = "image", msg.Photo[len(msg.Photo)-1].FileID
	}
	if msg.Document != nil {
		mediaCount++
		if msg.Document.MimeType != "application/pdf" {
			return m, errors.New("unsupported Telegram document")
		}
		kind, attachment = "document", msg.Document.FileID
	}
	if msg.Audio != nil {
		mediaCount++
		kind, attachment = "audio", msg.Audio.FileID
	}
	if msg.Voice != nil {
		mediaCount++
		kind, attachment = "audio", msg.Voice.FileID
	}
	if mediaCount > 1 {
		return m, errors.New("multiple Telegram attachments unsupported")
	}
	if kind != "" {
		if !c.AllowsMedia(kind) || !validTelegramFileID(attachment) {
			return m, errors.New("unsupported Telegram attachment")
		}
	}
	text := strings.TrimSpace(msg.Text)
	if text == "" {
		text = strings.TrimSpace(msg.Caption)
	}
	if text == "" && kind != "" {
		text = "[Customer sent an attachment without a caption]"
	}
	if text == "" || utf8.RuneCountInString(text) > 2000 {
		return m, errors.New("invalid Telegram text")
	}
	sender := strconv.FormatInt(msg.From.ID, 10)
	if !c.allows(sender) {
		return m, errors.New("sender not allowed")
	}
	quoteID := ""
	if msg.ReplyToMessage != nil && msg.ReplyToMessage.MessageID > 0 {
		quoteID = strconv.FormatInt(msg.ReplyToMessage.MessageID, 10)
	}
	return Message{
		Account: c.Account, Device: "telegram", Chat: sender, Target: sender, Sender: sender,
		ID: strconv.FormatInt(msg.MessageID, 10), Text: text, QuoteID: quoteID,
		MediaKind: kind, AttachmentID: attachment,
	}, nil
}

func (c Connection) telegramEndpoint(method string) string {
	return telegramBase(c) + "/bot" + c.Token + "/" + method
}

func telegramClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, Transport: telegramTransport, CheckRedirect: func(*http.Request, []*http.Request) error {
		return errors.New("redirect denied")
	}}
}

var telegramTransport http.RoundTripper

func (c Connection) sendTelegram(ctx context.Context, m Message, answer string) Delivery {
	rejected := Delivery{State: "delivery_rejected"}
	unknown := Delivery{State: "delivery_unknown"}
	if utf8.RuneCountInString(answer) > 4096 {
		return rejected
	}
	chatID, err := strconv.ParseInt(m.Target, 10, 64)
	if err != nil {
		return rejected
	}
	payload := map[string]any{"chat_id": chatID, "text": answer, "disable_web_page_preview": true}
	if replyID, err := strconv.ParseInt(m.ID, 10, 64); err == nil && replyID > 0 {
		payload["reply_to_message_id"] = replyID
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return rejected
	}
	callCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(callCtx, http.MethodPost, c.telegramEndpoint("sendMessage"), bytes.NewReader(raw))
	if err != nil {
		return rejected
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	res, err := telegramClient(15 * time.Second).Do(req)
	if err != nil {
		if errors.Is(callCtx.Err(), context.DeadlineExceeded) {
			return unknown
		}
		return unknown
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 65537))
	if err != nil || len(body) > 65536 {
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
	if json.Unmarshal(body, &parsed) != nil {
		if res.StatusCode >= 400 && res.StatusCode < 500 && res.StatusCode != 408 {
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

func (c Connection) downloadTelegram(ctx context.Context, m Message) (Attachment, error) {
	fail := errors.New("media unavailable")
	if !c.AllowsMessage(m) || !c.AllowsMedia(m.MediaKind) || !validTelegramFileID(m.AttachmentID) {
		return Attachment{}, fail
	}
	callCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	getFileURL := c.telegramEndpoint("getFile") + "?file_id=" + url.QueryEscape(m.AttachmentID)
	req, err := http.NewRequestWithContext(callCtx, http.MethodGet, getFileURL, nil)
	if err != nil {
		return Attachment{}, fail
	}
	res, err := telegramClient(20 * time.Second).Do(req)
	if err != nil {
		return Attachment{}, fail
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 65537))
	res.Body.Close()
	if err != nil || len(raw) > 65536 || res.StatusCode != http.StatusOK {
		return Attachment{}, fail
	}
	var info struct {
		OK     bool `json:"ok"`
		Result struct {
			FilePath string `json:"file_path"`
		} `json:"result"`
	}
	if json.Unmarshal(raw, &info) != nil || !info.OK || info.Result.FilePath == "" || len(info.Result.FilePath) > 512 ||
		strings.HasPrefix(info.Result.FilePath, "/") || strings.ContainsAny(info.Result.FilePath, "\\?#\x00\r\n") ||
		path.Clean(info.Result.FilePath) != info.Result.FilePath || strings.HasPrefix(info.Result.FilePath, "..") {
		return Attachment{}, fail
	}
	parts := strings.Split(info.Result.FilePath, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	fileURL := telegramBase(c) + "/file/bot" + c.Token + "/" + strings.Join(parts, "/")
	fileReq, err := http.NewRequestWithContext(callCtx, http.MethodGet, fileURL, nil)
	if err != nil {
		return Attachment{}, fail
	}
	fileRes, err := telegramClient(20 * time.Second).Do(fileReq)
	if err != nil {
		return Attachment{}, fail
	}
	if fileRes.ContentLength > MaxAttachment {
		fileRes.Body.Close()
		return Attachment{}, fail
	}
	data, err := io.ReadAll(io.LimitReader(fileRes.Body, MaxAttachment+1))
	fileRes.Body.Close()
	if err != nil || len(data) > MaxAttachment || fileRes.StatusCode != http.StatusOK {
		return Attachment{}, fail
	}
	return ValidateAttachment(data, m.MediaKind)
}
