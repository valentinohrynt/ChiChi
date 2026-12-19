// Package speech provides pluggable speech-to-text and text-to-speech
// contracts with a bounded OpenAI/OpenAI-compatible HTTP implementation.
package speech

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type AudioInput struct {
	Bytes    []byte `json:"-"`
	MIME     string `json:"mime"`
	Filename string `json:"filename,omitempty"`
}

type STTOptions struct {
	Language    string   `json:"language,omitempty"`
	Prompt      string   `json:"prompt,omitempty"`
	Temperature *float64 `json:"temperature,omitempty"`
}

type Transcript struct {
	Text       string `json:"text"`
	Language   string `json:"language,omitempty"`
	DurationMS int64  `json:"duration_ms,omitempty"`
	Provider   string `json:"provider"`
}

type STTProvider interface {
	ID() string
	Capabilities() STTCapabilities
	Transcribe(ctx context.Context, input AudioInput, opts STTOptions) (Transcript, error)
}

type STTCapabilities struct {
	LanguageDetection bool `json:"language_detection"`
	Timestamps        bool `json:"timestamps"`
	Local             bool `json:"local"`
}

type TTSRequest struct {
	Text     string  `json:"text"`
	Voice    string  `json:"voice"`
	Model    string  `json:"model,omitempty"`
	Format   string  `json:"format,omitempty"`
	Speed    float64 `json:"speed,omitempty"`
	Language string  `json:"language,omitempty"`
}

type AudioOutput struct {
	Bytes    []byte `json:"-"`
	MIME     string `json:"mime"`
	Format   string `json:"format"`
	Provider string `json:"provider"`
}

type TTSProvider interface {
	ID() string
	Capabilities() TTSCapabilities
	Synthesize(ctx context.Context, request TTSRequest) (AudioOutput, error)
}

type TTSCapabilities struct {
	Formats []string `json:"formats"`
	Local   bool     `json:"local"`
}

var languagePattern = regexp.MustCompile(`^[a-zA-Z]{2,3}(-[a-zA-Z0-9]{2,8})?$`)
var voicePattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

func validMIME(mime string) bool {
	switch strings.ToLower(strings.TrimSpace(strings.Split(mime, ";")[0])) {
	case "audio/mpeg", "audio/mp3", "audio/ogg", "audio/wav", "audio/wave", "audio/x-wav", "audio/mp4", "audio/m4a", "audio/webm", "audio/flac":
		return true
	default:
		return false
	}
}

type OpenAIConfig struct {
	ID        string
	BaseURL   string
	APIKey    string
	Model     string
	MaxBytes  int64
	Timeout   time.Duration
	Transport http.RoundTripper
	Local     bool
}

func (c OpenAIConfig) normalized() (OpenAIConfig, error) {
	if strings.TrimSpace(c.ID) == "" || len(c.ID) > 64 || strings.TrimSpace(c.Model) == "" || len(c.Model) > 191 {
		return c, errors.New("invalid speech provider ID or model")
	}
	if c.BaseURL == "" {
		c.BaseURL = "https://api.openai.com/v1"
	}
	c.BaseURL = strings.TrimRight(c.BaseURL, "/")
	if !strings.HasPrefix(c.BaseURL, "https://") && !(strings.HasPrefix(c.BaseURL, "http://localhost") || strings.HasPrefix(c.BaseURL, "http://127.0.0.1")) {
		return c, errors.New("speech endpoint must use HTTPS or localhost")
	}
	if !c.Local && strings.TrimSpace(c.APIKey) == "" {
		return c, errors.New("speech API key required")
	}
	if c.MaxBytes == 0 {
		c.MaxBytes = 10 * 1024 * 1024
	}
	if c.MaxBytes < 1024 || c.MaxBytes > 25*1024*1024 {
		return c, errors.New("speech size limit out of range")
	}
	if c.Timeout <= 0 || c.Timeout > 60*time.Second {
		c.Timeout = 25 * time.Second
	}
	return c, nil
}

// OpenAICompatibleSTT supports OpenAI Whisper and compatible local endpoints
// (for example a local whisper.cpp HTTP server) without mandatory credentials.
type OpenAICompatibleSTT struct {
	cfg OpenAIConfig
}

func NewOpenAICompatibleSTT(cfg OpenAIConfig) (*OpenAICompatibleSTT, error) {
	cfg, err := cfg.normalized()
	if err != nil {
		return nil, err
	}
	return &OpenAICompatibleSTT{cfg: cfg}, nil
}

func (p *OpenAICompatibleSTT) ID() string { return p.cfg.ID }
func (p *OpenAICompatibleSTT) Capabilities() STTCapabilities {
	return STTCapabilities{LanguageDetection: !p.cfg.Local, Timestamps: false, Local: p.cfg.Local}
}

func (p *OpenAICompatibleSTT) Transcribe(ctx context.Context, input AudioInput, opts STTOptions) (Transcript, error) {
	var transcript Transcript
	if len(input.Bytes) == 0 || int64(len(input.Bytes)) > p.cfg.MaxBytes || !validMIME(input.MIME) {
		return transcript, errors.New("invalid or oversized audio input")
	}
	if opts.Language != "" && !languagePattern.MatchString(opts.Language) {
		return transcript, errors.New("invalid language code")
	}
	if len(opts.Prompt) > 1000 || utf8.RuneCountInString(opts.Prompt) > 500 {
		return transcript, errors.New("transcription prompt too long")
	}
	if opts.Temperature != nil && (*opts.Temperature < 0 || *opts.Temperature > 1) {
		return transcript, errors.New("invalid transcription temperature")
	}
	extension := "audio"
	switch strings.ToLower(input.MIME) {
	case "audio/mpeg", "audio/mp3":
		extension = "mp3"
	case "audio/ogg":
		extension = "ogg"
	case "audio/wav", "audio/wave", "audio/x-wav":
		extension = "wav"
	case "audio/mp4", "audio/m4a":
		extension = "m4a"
	case "audio/webm":
		extension = "webm"
	case "audio/flac":
		extension = "flac"
	}
	filename := input.Filename
	if filename == "" {
		filename = "audio." + extension
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		return transcript, err
	}
	if _, err := part.Write(input.Bytes); err != nil {
		return transcript, err
	}
	if err := writer.WriteField("model", p.cfg.Model); err != nil {
		return transcript, err
	}
	if err := writer.WriteField("response_format", "verbose_json"); err != nil {
		return transcript, err
	}
	if opts.Language != "" {
		if err := writer.WriteField("language", opts.Language); err != nil {
			return transcript, err
		}
	}
	if opts.Prompt != "" {
		if err := writer.WriteField("prompt", opts.Prompt); err != nil {
			return transcript, err
		}
	}
	if opts.Temperature != nil {
		if err := writer.WriteField("temperature", fmt.Sprintf("%.2f", *opts.Temperature)); err != nil {
			return transcript, err
		}
	}
	if err := writer.Close(); err != nil {
		return transcript, err
	}
	endpoint := p.cfg.BaseURL + "/audio/transcriptions"
	callCtx, cancel := context.WithTimeout(ctx, p.cfg.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(callCtx, http.MethodPost, endpoint, &body)
	if err != nil {
		return transcript, err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Accept", "application/json")
	if p.cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.cfg.APIKey)
	}
	client := &http.Client{Timeout: p.cfg.Timeout, Transport: p.cfg.Transport, CheckRedirect: func(*http.Request, []*http.Request) error {
		return errors.New("speech redirects denied")
	}}
	res, err := client.Do(req)
	if err != nil {
		return transcript, errors.New("speech transcription service unavailable")
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1024*1024+1))
	if err != nil || len(raw) > 1024*1024 || res.StatusCode != http.StatusOK {
		return transcript, fmt.Errorf("speech transcription failed (HTTP %d)", res.StatusCode)
	}
	var parsed struct {
		Text     string  `json:"text"`
		Language string  `json:"language"`
		Duration float64 `json:"duration"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return transcript, errors.New("invalid transcription response")
	}
	text := strings.TrimSpace(parsed.Text)
	if text == "" || utf8.RuneCountInString(text) > 32000 {
		return transcript, errors.New("invalid transcript")
	}
	language := parsed.Language
	if language != "" && !languagePattern.MatchString(language) {
		language = ""
	}
	if opts.Language != "" {
		language = opts.Language
	}
	return Transcript{Text: text, Language: language, DurationMS: int64(parsed.Duration * 1000), Provider: p.cfg.ID}, nil
}

type OpenAITTS struct {
	cfg OpenAIConfig
}

func NewOpenAITTS(cfg OpenAIConfig) (*OpenAITTS, error) {
	cfg, err := cfg.normalized()
	if err != nil {
		return nil, err
	}
	return &OpenAITTS{cfg: cfg}, nil
}

func (p *OpenAITTS) ID() string { return p.cfg.ID }
func (p *OpenAITTS) Capabilities() TTSCapabilities {
	return TTSCapabilities{Formats: []string{"mp3", "opus", "aac", "flac", "wav", "pcm"}, Local: p.cfg.Local}
}

func (p *OpenAITTS) Synthesize(ctx context.Context, request TTSRequest) (AudioOutput, error) {
	var output AudioOutput
	text := strings.TrimSpace(request.Text)
	if text == "" || utf8.RuneCountInString(text) > 4096 {
		return output, errors.New("TTS text must contain 1-4096 characters")
	}
	if !voicePattern.MatchString(request.Voice) {
		return output, errors.New("invalid TTS voice")
	}
	format := strings.ToLower(strings.TrimSpace(request.Format))
	if format == "" {
		format = "mp3"
	}
	mime := ""
	switch format {
	case "mp3":
		mime = "audio/mpeg"
	case "opus":
		mime = "audio/ogg"
	case "aac":
		mime = "audio/aac"
	case "flac":
		mime = "audio/flac"
	case "wav":
		mime = "audio/wav"
	case "pcm":
		mime = "audio/pcm"
	default:
		return output, errors.New("unsupported TTS format")
	}
	speed := request.Speed
	if speed == 0 {
		speed = 1.0
	}
	if speed < 0.25 || speed > 4.0 {
		return output, errors.New("TTS speed out of range")
	}
	if request.Language != "" && !languagePattern.MatchString(request.Language) {
		return output, errors.New("invalid TTS language")
	}
	model := request.Model
	if model == "" {
		model = p.cfg.Model
	}
	payload := map[string]any{"model": model, "input": text, "voice": request.Voice, "response_format": format, "speed": speed}
	if request.Language != "" {
		payload["language"] = request.Language
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return output, err
	}
	endpoint := p.cfg.BaseURL + "/audio/speech"
	callCtx, cancel := context.WithTimeout(ctx, p.cfg.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(callCtx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return output, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", mime)
	if p.cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.cfg.APIKey)
	}
	client := &http.Client{Timeout: p.cfg.Timeout, Transport: p.cfg.Transport, CheckRedirect: func(*http.Request, []*http.Request) error {
		return errors.New("speech redirects denied")
	}}
	res, err := client.Do(req)
	if err != nil {
		return output, errors.New("speech synthesis service unavailable")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return output, fmt.Errorf("speech synthesis failed (HTTP %d)", res.StatusCode)
	}
	limit := p.cfg.MaxBytes
	if limit <= 0 || limit > 16*1024*1024 {
		limit = 16 * 1024 * 1024
	}
	audio, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(audio) == 0 || int64(len(audio)) > limit {
		return output, errors.New("speech synthesis response empty or too large")
	}
	return AudioOutput{Bytes: audio, MIME: mime, Format: format, Provider: p.cfg.ID}, nil
}

type Registry struct {
	mu  sync.RWMutex
	stt map[string]STTProvider
	tts map[string]TTSProvider
}

func NewRegistry() *Registry {
	return &Registry{stt: map[string]STTProvider{}, tts: map[string]TTSProvider{}}
}

func (r *Registry) RegisterSTT(provider STTProvider) error {
	if provider == nil || strings.TrimSpace(provider.ID()) == "" {
		return errors.New("invalid STT provider")
	}
	r.mu.Lock()
	r.stt[provider.ID()] = provider
	r.mu.Unlock()
	return nil
}

func (r *Registry) RegisterTTS(provider TTSProvider) error {
	if provider == nil || strings.TrimSpace(provider.ID()) == "" {
		return errors.New("invalid TTS provider")
	}
	r.mu.Lock()
	r.tts[provider.ID()] = provider
	r.mu.Unlock()
	return nil
}

func (r *Registry) STT(id string) (STTProvider, error) {
	r.mu.RLock()
	provider, ok := r.stt[id]
	r.mu.RUnlock()
	if !ok {
		return nil, errors.New("STT provider not configured")
	}
	return provider, nil
}

func (r *Registry) TTS(id string) (TTSProvider, error) {
	r.mu.RLock()
	provider, ok := r.tts[id]
	r.mu.RUnlock()
	if !ok {
		return nil, errors.New("TTS provider not configured")
	}
	return provider, nil
}
