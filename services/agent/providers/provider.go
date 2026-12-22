package providers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Type identifies one model provider adapter.
type Type string

const (
	TypeOpenAI           Type = "openai"
	TypeGemini           Type = "gemini"
	TypeOpenRouter       Type = "openrouter"
	TypeOllama           Type = "ollama"
	TypeOpenAICompatible Type = "openai_compatible"
)

// Capability describes an optional provider feature.
type Capability string

const (
	CapabilityChat             Capability = "chat"
	CapabilityStructuredOutput Capability = "structured_output"
	CapabilityToolCalling      Capability = "tool_calling"
	CapabilityStreaming        Capability = "streaming"
	CapabilityImageInput       Capability = "image_input"
	CapabilityAudioInput       Capability = "audio_input"
	CapabilityEmbeddings       Capability = "embeddings"
)

// Capabilities is an explicit capability set. Absence means unsupported; callers
// must inspect it instead of assuming every provider implements every feature.
type Capabilities struct {
	Chat             bool `json:"chat"`
	StructuredOutput bool `json:"structured_output"`
	ToolCalling      bool `json:"tool_calling"`
	Streaming        bool `json:"streaming"`
	ImageInput       bool `json:"image_input"`
	AudioInput       bool `json:"audio_input"`
	Embeddings       bool `json:"embeddings"`
}

// Supports reports whether the capability is declared.
func (c Capabilities) Supports(cap Capability) bool {
	switch cap {
	case CapabilityChat:
		return c.Chat
	case CapabilityStructuredOutput:
		return c.StructuredOutput
	case CapabilityToolCalling:
		return c.ToolCalling
	case CapabilityStreaming:
		return c.Streaming
	case CapabilityImageInput:
		return c.ImageInput
	case CapabilityAudioInput:
		return c.AudioInput
	case CapabilityEmbeddings:
		return c.Embeddings
	default:
		return false
	}
}

// Config is the persisted provider configuration. APIKey is encrypted at rest
// and must never be returned by Public().
type Config struct {
	ID          string            `json:"id"`
	Workspace   string            `json:"workspace,omitempty"`
	Type        Type              `json:"type"`
	DisplayName string            `json:"display_name"`
	BaseURL     string            `json:"base_url,omitempty"`
	Model       string            `json:"model"`
	APIKey      string            `json:"api_key,omitempty"`
	HasKey      bool              `json:"has_key,omitempty"`
	APIMode     string            `json:"api_mode,omitempty"`
	TimeoutMS   int               `json:"timeout_ms,omitempty"`
	MaxRetries  int               `json:"max_retries,omitempty"`
	Enabled     bool              `json:"enabled"`
	Revision    string            `json:"revision,omitempty"`
	Transport   http.RoundTripper `json:"-"`
}

var (
	configIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
	modelPattern    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@+-]{0,190}$`)
)

// Validate checks configuration shape without performing network calls.
func (c Config) Validate() error {
	if !configIDPattern.MatchString(c.ID) {
		return errors.New("invalid provider ID")
	}
	if len(strings.TrimSpace(c.DisplayName)) > 100 || len(c.APIKey) > 8192 || len(c.Model) > 191 || !modelPattern.MatchString(c.Model) {
		return errors.New("invalid provider display name, model or key")
	}
	if strings.TrimSpace(c.DisplayName) == "" {
		c.DisplayName = c.ID
	}
	if c.TimeoutMS == 0 {
		c.TimeoutMS = 30000
	}
	if c.TimeoutMS < 100 || c.TimeoutMS > 120000 || c.MaxRetries < 0 || c.MaxRetries > 5 {
		return errors.New("provider timeout or retry limit out of range")
	}
	if c.Workspace != "" && len(c.Workspace) > 64 {
		return errors.New("invalid workspace")
	}
	switch c.Type {
	case TypeOpenAI, TypeGemini, TypeOpenRouter:
		if c.APIKey == "" {
			return errors.New("provider API key required")
		}
	case TypeOllama:
		// Local Ollama requires no key.
	case TypeOpenAICompatible:
		// Self-hosted gateways may intentionally omit a key.
	default:
		return errors.New("unsupported provider type")
	}
	base := strings.TrimSpace(c.BaseURL)
	if base == "" {
		switch c.Type {
		case TypeOpenAI:
			base = "https://api.openai.com/v1"
		case TypeGemini:
			base = "https://generativelanguage.googleapis.com/v1beta"
		case TypeOpenRouter:
			base = "https://openrouter.ai/api/v1"
		case TypeOllama:
			base = "http://127.0.0.1:11434/v1"
		case TypeOpenAICompatible:
			return errors.New("OpenAI-compatible endpoint requires base_url")
		}
	}
	if err := validateBaseURL(base, c.Type); err != nil {
		return err
	}
	switch c.Type {
	case TypeGemini:
		if c.APIMode != "" && c.APIMode != "generate_content" {
			return errors.New("Gemini provider supports generate_content API mode only")
		}
	case TypeOllama:
		if c.APIMode != "" && c.APIMode != "chat_completions" && c.APIMode != "ollama_chat" {
			return errors.New("Ollama provider supports chat_completions or ollama_chat API mode only")
		}
	default:
		if c.APIMode != "" && c.APIMode != "chat_completions" {
			return errors.New("provider supports chat_completions API mode only")
		}
	}
	return nil
}

func validateBaseURL(raw string, typ Type) error {
	if len(raw) > 2048 {
		return errors.New("provider base URL too long")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("invalid provider base URL")
	}
	host := strings.ToLower(u.Hostname())
	local := host == "localhost" || host == "127.0.0.1" || host == "::1"
	if u.Scheme != "https" && !(u.Scheme == "http" && local && (typ == TypeOllama || typ == TypeOpenAICompatible)) {
		return errors.New("provider endpoint must use HTTPS (HTTP is only allowed for local Ollama or compatible endpoints)")
	}
	return nil
}

func (c Config) baseURL() string {
	base := strings.TrimRight(strings.TrimSpace(c.BaseURL), "/")
	if base != "" {
		return base
	}
	switch c.Type {
	case TypeOpenAI:
		return "https://api.openai.com/v1"
	case TypeGemini:
		return "https://generativelanguage.googleapis.com/v1beta"
	case TypeOpenRouter:
		return "https://openrouter.ai/api/v1"
	case TypeOllama:
		return "http://127.0.0.1:11434/v1"
	}
	return ""
}

func (c Config) Timeout() time.Duration {
	if c.TimeoutMS <= 0 {
		return 30 * time.Second
	}
	return time.Duration(c.TimeoutMS) * time.Millisecond
}

// Public removes credentials before a config crosses a UI or agent boundary.
func (c Config) Public() Config {
	c.HasKey = c.APIKey != ""
	c.APIKey = ""
	return c
}

// CapabilitiesFor derives declared capabilities for a config. Providers may
// report a narrower set at runtime (for example, a local model without tools).
func CapabilitiesFor(c Config) Capabilities {
	switch c.Type {
	case TypeOpenAI:
		return Capabilities{Chat: true, StructuredOutput: true, ToolCalling: true, Streaming: false, ImageInput: true, AudioInput: false, Embeddings: true}
	case TypeGemini:
		return Capabilities{Chat: true, StructuredOutput: true, ToolCalling: true, Streaming: false, ImageInput: true, AudioInput: false, Embeddings: true}
	case TypeOpenRouter:
		return Capabilities{Chat: true, StructuredOutput: true, ToolCalling: true, Streaming: false, ImageInput: true}
	case TypeOllama, TypeOpenAICompatible:
		return Capabilities{Chat: true, StructuredOutput: true, ToolCalling: true}
	default:
		return Capabilities{}
	}
}

// Message is a normalized chat message.
type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	Name       string     `json:"name,omitempty"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	Images     []Image    `json:"images,omitempty"`
}

type Image struct {
	MIME   string `json:"mime"`
	URL    string `json:"url,omitempty"`
	Base64 string `json:"base64,omitempty"`
	Detail string `json:"detail,omitempty"`
}

type ToolDefinition struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters"`
}

type ToolCall struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// Request is a provider-neutral completion request.
type Request struct {
	Model          string           `json:"model,omitempty"`
	Messages       []Message        `json:"messages"`
	Tools          []ToolDefinition `json:"tools,omitempty"`
	ToolChoice     string           `json:"tool_choice,omitempty"`
	ResponseSchema json.RawMessage  `json:"response_schema,omitempty"`
	MaxTokens      int              `json:"max_tokens,omitempty"`
	Temperature    *float64         `json:"temperature,omitempty"`
	Stream         bool             `json:"stream,omitempty"`
}

type Usage struct {
	InputTokens     int64   `json:"input_tokens"`
	OutputTokens    int64   `json:"output_tokens"`
	CachedTokens    int64   `json:"cached_tokens,omitempty"`
	ReportedCostUSD float64 `json:"reported_cost_usd,omitempty"`
	HasReportedCost bool    `json:"has_reported_cost,omitempty"`
}

type Response struct {
	Provider     string          `json:"provider"`
	Model        string          `json:"model"`
	Content      string          `json:"content"`
	ToolCalls    []ToolCall      `json:"tool_calls,omitempty"`
	FinishReason string          `json:"finish_reason,omitempty"`
	Usage        Usage           `json:"usage"`
	Structured   json.RawMessage `json:"structured,omitempty"`
	Raw          json.RawMessage `json:"-"`
}

type EmbeddingRequest struct {
	Model      string   `json:"model,omitempty"`
	InputType  string   `json:"input_type,omitempty"`
	Dimensions int      `json:"dimensions,omitempty"`
	Inputs     []string `json:"inputs"`
}

type EmbeddingResponse struct {
	Provider   string      `json:"provider"`
	Model      string      `json:"model"`
	ProviderID string      `json:"-"`
	Dimensions int         `json:"dimensions"`
	Vectors    [][]float32 `json:"-"`
	Usage      Usage       `json:"usage"`
}

// Provider is a configured model adapter. Embed is optional and exposed via
// Embedder instead.
type Provider interface {
	Config() Config
	Capabilities() Capabilities
	Complete(ctx context.Context, req Request) (Response, error)
}

// Embedder is implemented only by providers that support embeddings.
type Embedder interface {
	Embed(ctx context.Context, req EmbeddingRequest) (EmbeddingResponse, error)
}

// ErrorKind is the shared provider error taxonomy. Routing and business code
// must branch on this classification, never on provider-specific strings.
type ErrorKind string

const (
	ErrTimeout            ErrorKind = "provider_timeout"
	ErrUnavailable        ErrorKind = "provider_unavailable"
	ErrCancelled          ErrorKind = "cancelled"
	ErrRateLimited        ErrorKind = "rate_limited"
	ErrServer             ErrorKind = "server_error"
	ErrInvalidCredentials ErrorKind = "invalid_credentials"
	ErrInvalidRequest     ErrorKind = "invalid_request"
	ErrPermission         ErrorKind = "permission_denied"
	ErrInvalidToolArgs    ErrorKind = "invalid_tool_arguments"
	ErrValidation         ErrorKind = "business_validation"
	ErrModelRefusal       ErrorKind = "model_refusal"
	ErrModelOutput        ErrorKind = "invalid_model_output"
	ErrUnsupported        ErrorKind = "unsupported_capability"
	ErrBudgetExhausted    ErrorKind = "budget_exhausted"
	ErrUnknown            ErrorKind = "unknown"
)

type ProviderError struct {
	Kind     ErrorKind
	Provider string
	Model    string
	Status   int
	Message  string
	Cause    error
}

func (e *ProviderError) Error() string {
	if e == nil {
		return ""
	}
	if e.Provider != "" {
		return fmt.Sprintf("%s (%s/%s): %s", e.Kind, e.Provider, e.Model, e.Message)
	}
	return fmt.Sprintf("%s: %s", e.Kind, e.Message)
}

func (e *ProviderError) Unwrap() error { return e.Cause }

// Retryable reports transient failures that a router may retry or fail over.
func (e *ProviderError) Retryable() bool {
	if e == nil {
		return false
	}
	switch e.Kind {
	case ErrTimeout, ErrUnavailable, ErrRateLimited, ErrServer:
		return true
	default:
		return false
	}
}

// IsBudgetExhausted reports the dedicated non-retryable acceptance budget
// exhaustion error, including when wrapped by an agent runtime.
func IsBudgetExhausted(err error) bool {
	if err == nil {
		return false
	}
	var pe *ProviderError
	if errors.As(err, &pe) && pe.Kind == ErrBudgetExhausted {
		return true
	}
	return strings.Contains(err.Error(), string(ErrBudgetExhausted))
}

// ClassifyError extracts the provider error taxonomy.
func ClassifyError(err error) *ProviderError {
	if err == nil {
		return nil
	}
	var pe *ProviderError
	if errors.As(err, &pe) {
		return pe
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return &ProviderError{Kind: ErrTimeout, Message: "provider deadline exceeded", Cause: err}
	}
	if errors.Is(err, context.Canceled) {
		return &ProviderError{Kind: ErrCancelled, Message: "provider request cancelled", Cause: err}
	}
	return &ProviderError{Kind: ErrUnavailable, Message: err.Error(), Cause: err}
}

func classifyStatus(provider, model string, status int) *ProviderError {
	kind := ErrUnavailable
	switch {
	case status == 401:
		kind = ErrInvalidCredentials
	case status == 403:
		kind = ErrPermission
	case status == 408 || status == 504:
		kind = ErrTimeout
	case status == 429:
		kind = ErrRateLimited
	case status >= 500:
		kind = ErrServer
	case status >= 400:
		kind = ErrInvalidRequest
	}
	return &ProviderError{Kind: kind, Provider: provider, Model: model, Status: status, Message: fmt.Sprintf("HTTP %d", status)}
}

// EstimateCost computes a local estimate only from caller-supplied rates.
// Provider-reported costs remain authoritative when present.
func EstimateCost(usage Usage, inputPerMillion, outputPerMillion float64) int64 {
	if inputPerMillion < 0 || outputPerMillion < 0 || math.IsNaN(inputPerMillion) || math.IsNaN(outputPerMillion) {
		return 0
	}
	micros := float64(usage.InputTokens)*inputPerMillion + float64(usage.OutputTokens)*outputPerMillion
	if micros <= 0 || math.IsInf(micros, 0) || micros > math.MaxInt64 {
		return 0
	}
	return int64(math.Round(micros))
}
