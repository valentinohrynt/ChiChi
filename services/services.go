package services

import (
	"app/services/agent"
	"app/services/gateways"
	"app/services/requests"
	"app/services/runtimeoptions"
	"app/services/vector"
	"context"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type Services struct {
	InternalDriver       string
	Vector               vector.Config
	Gateways             map[string]gateways.Connection
	GatewayConfigInvalid bool
	LiveEnabled          bool
	InboundEnabled       bool
	AutoReplyEnabled     bool
	MemoryEnabled        bool
	IntentReview         bool
	ResponseReview       bool
	ResponseRepair       bool
	ContextBoundaries    bool
	RetentionDays        int
	AI                   agent.Config
	Features             FeatureFlags
	FeatureFlagsLocked   bool
	Requests             requests.Config
	TranscriptionKey     string
	TranscriptionModel   string
	AdminUsername        string
	AdminPassword        string
	TrustedProxies       []string
	TrustedHosts         []string
}

// FeatureFlags gates new platform capabilities; every flag defaults to false.
type FeatureFlags struct {
	UnifiedProviderEnabled  bool
	ModelFallbackEnabled    bool
	WorkflowStudioEnabled   bool
	WorkflowDurableEnabled  bool
	AdvancedRAGEnabled      bool
	WebsiteKnowledgeEnabled bool
	VisualHashSearchEnabled bool
	LocalVectorEnabled      bool
	VisualRerankingEnabled  bool
	TelegramEnabled         bool
	WebChatEnabled          bool
	EmailEnabled            bool
	TTSEnabled              bool
	AdvancedCRMEnabled      bool
	AICopilotEnabled        bool
	MCPServerEnabled        bool
	PaymentEnabled          bool
	BookingEnabled          bool
	EvaluationEnabled       bool
	OpenTelemetryEnabled    bool
}

func loadFeatures(env *config.Env) FeatureFlags {
	values := make(map[string]bool, len(featureFlagKeys))
	for _, key := range featureFlagKeys {
		values[key] = env.String(key, "false") == "true"
	}
	return applyFeatureFlagOverrides(FeatureFlags{}, values)
}
func New(env *config.Env, app *laravel.App) Services {
	options := map[string]string{}
	for _, key := range []string{"CHICHI_DEPLOYMENT_ID", "CHICHI_DOCUMENT_OCR", "CHICHI_OCR_LANGUAGE", "CHICHI_MCP_STDIO_FILE", "CHICHI_CONTACT_ACL", "CHICHI_CAMPAIGNS_ENABLED", "CHICHI_SSO_PROXY_SECRET", "CHICHI_SSO_ADMIN_SUBJECT", "CHICHI_PLUGIN_CATALOG_FILE", "CHICHI_WORKSPACE_DIRECTORY", "CHICHI_WEB_CHAT_ORIGINS", "CHICHI_WEB_CHAT_IDENTITY_SECRET", "CHICHI_STRIPE_WEBHOOK_SECRET", "VOYAGE_API_KEY", "CHICHI_EMBEDDING_PROVIDER_ID", "CHICHI_EMBEDDING_MODEL", "CHICHI_EMBEDDING_DIMENSIONS", "CHICHI_EMBEDDING_REVISION", "CHICHI_EMBEDDING_BASE_URL", "CHICHI_ADVANCED_RAG_MODE", "CHICHI_RAG_RERANK_ENABLED", "CHICHI_RAG_REWRITE_ENABLED", "CHICHI_VISUAL_MODE", "CHICHI_TTS_API_KEY", "CHICHI_TTS_BASE_URL", "CHICHI_TTS_MODEL", "CHICHI_TTS_VOICE", "CHICHI_TTS_FORMAT", "CHICHI_TTS_LOCAL", "CHICHI_STT_API_KEY", "CHICHI_STT_BASE_URL", "CHICHI_STT_MODEL", "CHICHI_STT_LOCAL", "CHICHI_TRANSCRIPTION_API_KEY", "CHICHI_TRANSCRIPTION_MODEL", "CHICHI_STRIPE_API_KEY", "CHICHI_PAYMENT_API_KEY", "CHICHI_STRIPE_BASE_URL", "CHICHI_CONTEXT_BUDGET_TOKENS", "CHICHI_ACCEPTANCE_BUDGET_ID", "CHICHI_ACCEPTANCE_MAX_MODEL_REQUESTS", "CHICHI_ACCEPTANCE_PROCESS_ID", "APP_URL", "CHICHI_WEBHOOK_GATE_LISTEN", "CHICHI_WEBHOOK_GATE_HOST", "CHICHI_CONTAINER_MODE"} {
		options[key] = env.String(key, "")
	}
	for _, key := range featureFlagKeys {
		options[key] = env.String(key, "false")
	}
	runtimeoptions.Configure(options)
	liveEnabled := env.String("CHICHI_GO_LIVE", "false") == "true"
	inboundEnabled := boolOption(env, "CHICHI_INBOUND_ENABLED", liveEnabled)
	autoReplyEnabled := boolOption(env, "CHICHI_AUTO_REPLY_ENABLED", liveEnabled)
	s := Services{InternalDriver: strings.SplitN(env.String("DATABASE_URL", "sqlite:storage/chichi-go.sqlite"), ":", 2)[0], Vector: vector.Config{Enabled: env.String("CHICHI_VECTOR_ENABLED", "false") == "true", VoyageKey: env.String("VOYAGE_API_KEY", ""), Model: env.String("VOYAGE_MULTIMODAL_MODEL", "voyage-multimodal-3"), QdrantURL: env.String("QDRANT_URL", "http://127.0.0.1:6333"), QdrantKey: env.String("QDRANT_API_KEY", ""), Collection: env.String("QDRANT_COLLECTION", "chichi_go"), Revision: env.String("CHICHI_VECTOR_REVISION", "1")}, MemoryEnabled: env.String("CHICHI_MEMORY_ENABLED", "false") == "true", IntentReview: env.String("CHICHI_INTENT_REVIEW", "false") == "true", ResponseReview: env.String("CHICHI_RESPONSE_REVIEW", "false") == "true", ResponseRepair: env.String("CHICHI_RESPONSE_REPAIR", "false") == "true", ContextBoundaries: env.String("CHICHI_CONTEXT_BOUNDARIES", "false") == "true", RetentionDays: env.Int("CHICHI_RETENTION_DAYS", 0), Gateways: map[string]gateways.Connection{}, TranscriptionKey: env.String("CHICHI_TRANSCRIPTION_API_KEY", ""), TranscriptionModel: env.String("CHICHI_TRANSCRIPTION_MODEL", "gpt-4o-mini-transcribe"), AdminUsername: env.String("CHICHI_ADMIN_USERNAME", ""), AdminPassword: env.String("CHICHI_ADMIN_PASSWORD", ""), TrustedProxies: env.List("TRUSTED_PROXIES"), TrustedHosts: env.List("TRUSTED_HOSTS"), Requests: requests.Config{Enabled: env.String("CHICHI_REQUESTS_ENABLED", "false") == "true", Mode: env.String("CHICHI_REQUESTS_MODE", "local"), URL: env.String("CHICHI_REQUESTS_URL", ""), Token: env.String("CHICHI_REQUESTS_TOKEN", "")}, LiveEnabled: liveEnabled, InboundEnabled: inboundEnabled, AutoReplyEnabled: autoReplyEnabled, FeatureFlagsLocked: env.String("CHICHI_FEATURE_FLAGS_LOCKED", "false") == "true", AI: agent.Config{Provider: env.String("AI_PROVIDER", "openrouter"), Key: env.String("AI_API_KEY", ""), Model: env.String("AI_MODEL", ""), Business: env.String("CHICHI_BUSINESS_NAME", "My Business")}}
	s.Features = loadFeatures(env)
	s.Requests.BookingEnabled = s.Features.BookingEnabled
	s.Requests.BookingProviderID = env.String("CHICHI_BOOKING_PROVIDER_ID", "")
	path := env.String("CHICHI_GATEWAYS_FILE", "")
	if path == "" {
		return s
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		s.GatewayConfigInvalid = true
		return s
	}
	file, err := os.Open(abs)
	if err != nil {
		s.GatewayConfigInvalid = true
		return s
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, 1024*1024+1))
	if err != nil {
		s.GatewayConfigInvalid = true
		return s
	}
	c, err := gateways.ParseConnections(raw)
	s.Gateways = c
	s.GatewayConfigInvalid = err != nil
	return s
}
func baseServices(ctx context.Context) *Services { return laravel.ServicesOf[*Services](ctx) }
func From(ctx context.Context) *Services {
	base := baseServices(ctx)
	s := *base
	state, err := LoadFeatureState(ctx)
	if err != nil {
		// Fail closed on unreadable overrides so gated features cannot stay on.
		s.Features = FeatureFlags{}
		s.Requests.BookingEnabled = false
		runtimeoptions.SetOverrides(disabledFeatureOverrides())
	} else {
		s.Features = state.Flags
		s.Requests.BookingEnabled = s.Features.BookingEnabled
		if state.Locked {
			runtimeoptions.SetOverrides(nil)
		} else {
			runtimeoptions.SetOverrides(featureOverrideStrings(state.Overrides))
		}
	}
	g, rev, err := GatewaySnapshot(ctx)
	if err != nil {
		s.GatewayConfigInvalid = true
		s.Gateways = nil
		return &s
	}
	s.Gateways = g
	if rev != "env" {
		s.GatewayConfigInvalid = false
	}
	// A valid encrypted override supersedes the file. An invalid file with no
	// override remains invalid rather than silently enabling an empty config.
	return &s
}
