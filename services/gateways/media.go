package gateways

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

type Attachment struct {
	Bytes []byte
	MIME  string
	Kind  string
}

const MaxAttachment = 5 * 1024 * 1024

func ValidateAttachment(b []byte, kind string) (Attachment, error) {
	fail := errors.New("invalid or unsupported attachment")
	if len(b) == 0 || len(b) > MaxAttachment {
		return Attachment{}, fail
	}
	mime := strings.Split(http.DetectContentType(b), ";")[0]
	switch kind {
	case "image":
		if mime == "image/webp" {
			if len(b) < 30 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WEBP" || int(binary.LittleEndian.Uint32(b[4:8]))+8 != len(b) {
				return Attachment{}, fail
			}
			var width, height int
			switch string(b[12:16]) {
			case "VP8X":
				width = 1 + int(b[24]) + (int(b[25]) << 8) + (int(b[26]) << 16)
				height = 1 + int(b[27]) + (int(b[28]) << 8) + (int(b[29]) << 16)
			case "VP8 ":
				if string(b[23:26]) != "\x9d\x01\x2a" {
					return Attachment{}, fail
				}
				width = int(binary.LittleEndian.Uint16(b[26:28]) & 0x3fff)
				height = int(binary.LittleEndian.Uint16(b[28:30]) & 0x3fff)
			case "VP8L":
				if b[20] != 0x2f {
					return Attachment{}, fail
				}
				v := binary.LittleEndian.Uint32(b[21:25])
				width = 1 + int(v&0x3fff)
				height = 1 + int((v>>14)&0x3fff)
			default:
				return Attachment{}, fail
			}
			if width < 1 || height < 1 || int64(width)*int64(height) > 16000000 {
				return Attachment{}, fail
			}
		} else {
			if mime != "image/png" && mime != "image/jpeg" {
				return Attachment{}, fail
			}
			cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
			if err != nil || cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > 16000000 {
				return Attachment{}, fail
			}
		}
	case "document":
		if mime != "application/pdf" || !bytes.HasPrefix(b, []byte("%PDF-")) {
			return Attachment{}, fail
		}
	case "audio":
		switch mime {
		case "application/ogg":
			mime = "audio/ogg"
		case "video/mp4":
			mime = "audio/mp4"
		case "audio/mpeg", "audio/ogg", "audio/wave", "audio/wav", "audio/mp4":
		default:
			return Attachment{}, fail
		}
	case "video":
		if mime != "video/mp4" || len(b) < 12 || string(b[4:8]) != "ftyp" {
			return Attachment{}, fail
		}
	default:
		return Attachment{}, fail
	}
	return Attachment{b, mime, kind}, nil
}
func (c Connection) request(ctx context.Context, m Message, method, endpoint string, body io.Reader, contentType string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.RemoteURL()+endpoint, body)
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if c.Auth == "basic" {
		req.SetBasicAuth(c.Username, c.Password)
	} else if c.Auth == "bearer" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	if c.Type == "gowa" {
		req.Header.Set("X-Device-Id", m.Device)
	} else if c.Type == "gramrift" && m.Device != "default" {
		req.Header.Set("X-GramRift-Profile", m.Device)
	}
	client := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("redirect denied") }}
	return client.Do(req)
}
func readBounded(r *http.Response, limit int64) ([]byte, error) {
	defer r.Body.Close()
	if r.StatusCode != 200 || r.ContentLength > limit {
		return nil, errors.New("gateway download failed")
	}
	b, e := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if e != nil || int64(len(b)) > limit {
		return nil, errors.New("response too large")
	}
	return b, nil
}
func (c Connection) Download(ctx context.Context, m Message) (Attachment, error) {
	fail := errors.New("media unavailable")
	if !c.AllowsMessage(m) || !c.AllowsMedia(m.MediaKind) {
		return Attachment{}, fail
	}
	var res *http.Response
	var err error
	switch c.Type {
	case "gowa":
		r, e := c.request(ctx, m, "GET", "/message/"+url.PathEscape(m.ID)+"/download?phone="+url.QueryEscape(m.Chat), nil, "")
		if e != nil {
			return Attachment{}, fail
		}
		raw, e := readBounded(r, 65536)
		if e != nil {
			return Attachment{}, fail
		}
		var meta struct {
			Code    string
			Results struct {
				FileURL  string `json:"file_url"`
				FileSize int64  `json:"file_size"`
			}
		}
		if json.Unmarshal(raw, &meta) != nil || meta.Code != "SUCCESS" || meta.Results.FileSize > MaxAttachment {
			return Attachment{}, fail
		}
		u, e := url.Parse(meta.Results.FileURL)
		if e != nil || !strings.HasPrefix(u.Path, "/statics/media/") || path.Clean(u.Path) != u.Path || strings.ContainsAny(u.Path, "\\%?#\x00\r\n\t ") || u.RawQuery != "" || u.Fragment != "" {
			return Attachment{}, fail
		}
		res, err = c.request(ctx, m, "GET", u.EscapedPath(), nil, "")
	case "gramrift":
		if !attachmentPattern.MatchString(m.AttachmentID) {
			return Attachment{}, fail
		}
		res, err = c.request(ctx, m, "GET", "/media/"+m.AttachmentID, nil, "")
	case "generic":
		b, _ := json.Marshal(map[string]string{"account_id": m.Account, "chat_id": m.Chat, "message_id": m.ID})
		res, err = c.request(ctx, m, "POST", c.MediaDownloadPath, bytes.NewReader(b), "application/json")
	case "telegram":
		return c.downloadTelegram(ctx, m)
	default:
		return Attachment{}, fail
	}
	if err != nil {
		return Attachment{}, fail
	}
	b, e := readBounded(res, MaxAttachment)
	if e != nil {
		return Attachment{}, e
	}
	return ValidateAttachment(b, m.MediaKind)
}
