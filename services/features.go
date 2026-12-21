package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"app/services/runtimeoptions"
	"go.laravel.com/cache"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
)

// FeatureFlagDef describes a dashboard-toggleable feature flag.
type FeatureFlagDef struct {
	Key         string
	Label       string
	Description string
	Group       string
	Requires    []string
	Setup       string
}

// FeatureFlagDefs is the canonical allowlist and presentation order for
// dashboard-managed feature flags.
var FeatureFlagDefs = []FeatureFlagDef{
	{Key: "CHICHI_ADK_ENABLED", Label: "ADK runtime", Description: "Allow explicit per-agent ADK runtime selection.", Group: "AI & agents", Setup: "Requires a configured model or unified provider."},
	{Key: "CHICHI_ADK_DEFAULT_RUNTIME", Label: "ADK as default runtime", Description: "Use ADK by default when no runtime is selected.", Group: "AI & agents", Requires: []string{"CHICHI_ADK_ENABLED"}},
	{Key: "CHICHI_UNIFIED_PROVIDER_ENABLED", Label: "Unified provider registry", Description: "Enable encrypted model providers, routes and routing at Providers & routing.", Group: "AI & agents", Setup: "Configure providers at Providers & routing after enabling."},
	{Key: "CHICHI_MODEL_FALLBACK_ENABLED", Label: "Model fallback routing", Description: "Allow deterministic fallback routes when the primary provider fails.", Group: "AI & agents", Requires: []string{"CHICHI_UNIFIED_PROVIDER_ENABLED"}},
	{Key: "CHICHI_ADVANCED_RAG_ENABLED", Label: "Advanced RAG", Description: "Enable pluggable embeddings and the advanced retrieval rollout.", Group: "AI & agents", Setup: "Requires an embedding provider and vector store configuration."},
	{Key: "CHICHI_WEBSITE_KNOWLEDGE_ENABLED", Label: "Website knowledge", Description: "Enable allowlisted website crawling and scheduled synchronization.", Group: "AI & agents", Requires: []string{"CHICHI_ADVANCED_RAG_ENABLED"}},
	{Key: "CHICHI_VISUAL_HASH_SEARCH_ENABLED", Label: "Visual hash search", Description: "Enable exact/perceptual hash matching and visual catalog indexing.", Group: "AI & agents", Setup: "Requires Voyage/Qdrant or local vector configuration."},
	{Key: "CHICHI_LOCAL_VECTOR_ENABLED", Label: "Local vector store", Description: "Use the local vector backend for visual search.", Group: "AI & agents", Setup: "Requires visual hash search and embedding configuration."},
	{Key: "CHICHI_VISUAL_RERANKING_ENABLED", Label: "Visual reranking", Description: "Rerank visual candidates with multimodal scoring.", Group: "AI & agents", Setup: "Requires visual hash search and a configured provider."},

	{Key: "CHICHI_TELEGRAM_ENABLED", Label: "Telegram channel", Description: "Allow Telegram gateway connections.", Group: "Channels & voice", Setup: "Requires Telegram gateway credentials."},
	{Key: "CHICHI_WEB_CHAT_ENABLED", Label: "Website live chat", Description: "Enable the web chat widget and visitor sessions.", Group: "Channels & voice", Setup: "Set CHICHI_WEB_CHAT_ORIGINS before accepting visitors."},
	{Key: "CHICHI_EMAIL_ENABLED", Label: "Email channel", Description: "Allow email gateway connections.", Group: "Channels & voice", Setup: "Requires email gateway configuration."},
	{Key: "CHICHI_TTS_ENABLED", Label: "Voice & audio", Description: "Enable speech synthesis and transcription.", Group: "Channels & voice", Setup: "Set CHICHI_TTS_API_KEY or CHICHI_TTS_LOCAL, plus STT settings."},

	{Key: "CHICHI_ADVANCED_CRM_ENABLED", Label: "Advanced CRM", Description: "Enable custom fields, pipelines, scoring and segmentation.", Group: "CRM & catalog"},
	{Key: "CHICHI_AI_COPILOT_ENABLED", Label: "AI CRM copilot", Description: "Enable AI-assisted CRM drafts and suggestions.", Group: "CRM & catalog", Requires: []string{"CHICHI_ADVANCED_CRM_ENABLED"}},

	{Key: "CHICHI_WORKFLOW_STUDIO_ENABLED", Label: "Workflow Studio", Description: "Enable visual workflow definitions, publishing and templates.", Group: "Operations & billing"},
	{Key: "CHICHI_WORKFLOW_DURABLE_ENABLED", Label: "Durable workflow execution", Description: "Allow workflow runs, approvals and debugging.", Group: "Operations & billing", Requires: []string{"CHICHI_WORKFLOW_STUDIO_ENABLED"}},
	{Key: "CHICHI_MCP_SERVER_ENABLED", Label: "MCP server", Description: "Expose read-only tools to external MCP clients.", Group: "Operations & billing", Setup: "Create access tokens after enabling."},
	{Key: "CHICHI_PAYMENT_ENABLED", Label: "Payments", Description: "Enable payment links, status synchronization and refunds.", Group: "Operations & billing", Setup: "Configure CHICHI_STRIPE_API_KEY and CHICHI_STRIPE_WEBHOOK_SECRET."},
	{Key: "CHICHI_BOOKING_ENABLED", Label: "Booking & reservations", Description: "Enable booking providers and reservation management.", Group: "Operations & billing", Setup: "Add a booking provider after enabling."},
	{Key: "CHICHI_EVALUATION_ENABLED", Label: "Evaluation & quality", Description: "Enable datasets, regression runs and quality review.", Group: "Operations & billing"},
	{Key: "CHICHI_OPENTELEMETRY_ENABLED", Label: "Observability & audit", Description: "Enable execution traces, cost analytics and performance percentiles.", Group: "Operations & billing"},
}

var featureFlagKeys = func() []string {
	keys := make([]string, 0, len(FeatureFlagDefs))
	for _, def := range FeatureFlagDefs {
		keys = append(keys, def.Key)
	}
	return keys
}()

var (
	ErrFeatureFlagsLocked   = errors.New("feature flags are locked by CHICHI_FEATURE_FLAGS_LOCKED")
	ErrFeatureFlagsRevision = errors.New("feature flags revision changed")
	ErrFeatureFlagsBusy     = errors.New("feature flags busy")
)

type FeatureDependencyError struct {
	Key      string
	Requires string
}

func (e *FeatureDependencyError) Error() string {
	return e.Key + " requires " + e.Requires + " to be enabled"
}

type FeatureState struct {
	Flags     FeatureFlags
	Env       FeatureFlags
	Overrides map[string]bool
	Revision  string
	Locked    bool
}

func IsFeatureFlag(key string) bool {
	for _, candidate := range featureFlagKeys {
		if candidate == key {
			return true
		}
	}
	return false
}

func FeatureFlagEnabled(flags FeatureFlags, key string) bool {
	return featureFlagValues(flags)[key]
}

func featureFlagValues(f FeatureFlags) map[string]bool {
	return map[string]bool{
		"CHICHI_ADK_ENABLED":                f.ADKEnabled,
		"CHICHI_ADK_DEFAULT_RUNTIME":        f.ADKDefaultRuntime,
		"CHICHI_UNIFIED_PROVIDER_ENABLED":   f.UnifiedProviderEnabled,
		"CHICHI_MODEL_FALLBACK_ENABLED":     f.ModelFallbackEnabled,
		"CHICHI_WORKFLOW_STUDIO_ENABLED":    f.WorkflowStudioEnabled,
		"CHICHI_WORKFLOW_DURABLE_ENABLED":   f.WorkflowDurableEnabled,
		"CHICHI_ADVANCED_RAG_ENABLED":       f.AdvancedRAGEnabled,
		"CHICHI_WEBSITE_KNOWLEDGE_ENABLED":  f.WebsiteKnowledgeEnabled,
		"CHICHI_VISUAL_HASH_SEARCH_ENABLED": f.VisualHashSearchEnabled,
		"CHICHI_LOCAL_VECTOR_ENABLED":       f.LocalVectorEnabled,
		"CHICHI_VISUAL_RERANKING_ENABLED":   f.VisualRerankingEnabled,
		"CHICHI_TELEGRAM_ENABLED":           f.TelegramEnabled,
		"CHICHI_WEB_CHAT_ENABLED":           f.WebChatEnabled,
		"CHICHI_EMAIL_ENABLED":              f.EmailEnabled,
		"CHICHI_TTS_ENABLED":                f.TTSEnabled,
		"CHICHI_ADVANCED_CRM_ENABLED":       f.AdvancedCRMEnabled,
		"CHICHI_AI_COPILOT_ENABLED":         f.AICopilotEnabled,
		"CHICHI_MCP_SERVER_ENABLED":         f.MCPServerEnabled,
		"CHICHI_PAYMENT_ENABLED":            f.PaymentEnabled,
		"CHICHI_BOOKING_ENABLED":            f.BookingEnabled,
		"CHICHI_EVALUATION_ENABLED":         f.EvaluationEnabled,
		"CHICHI_OPENTELEMETRY_ENABLED":      f.OpenTelemetryEnabled,
	}
}

func applyFeatureFlagOverrides(base FeatureFlags, overrides map[string]bool) FeatureFlags {
	for key, value := range overrides {
		switch key {
		case "CHICHI_ADK_ENABLED":
			base.ADKEnabled = value
		case "CHICHI_ADK_DEFAULT_RUNTIME":
			base.ADKDefaultRuntime = value
		case "CHICHI_UNIFIED_PROVIDER_ENABLED":
			base.UnifiedProviderEnabled = value
		case "CHICHI_MODEL_FALLBACK_ENABLED":
			base.ModelFallbackEnabled = value
		case "CHICHI_WORKFLOW_STUDIO_ENABLED":
			base.WorkflowStudioEnabled = value
		case "CHICHI_WORKFLOW_DURABLE_ENABLED":
			base.WorkflowDurableEnabled = value
		case "CHICHI_ADVANCED_RAG_ENABLED":
			base.AdvancedRAGEnabled = value
		case "CHICHI_WEBSITE_KNOWLEDGE_ENABLED":
			base.WebsiteKnowledgeEnabled = value
		case "CHICHI_VISUAL_HASH_SEARCH_ENABLED":
			base.VisualHashSearchEnabled = value
		case "CHICHI_LOCAL_VECTOR_ENABLED":
			base.LocalVectorEnabled = value
		case "CHICHI_VISUAL_RERANKING_ENABLED":
			base.VisualRerankingEnabled = value
		case "CHICHI_TELEGRAM_ENABLED":
			base.TelegramEnabled = value
		case "CHICHI_WEB_CHAT_ENABLED":
			base.WebChatEnabled = value
		case "CHICHI_EMAIL_ENABLED":
			base.EmailEnabled = value
		case "CHICHI_TTS_ENABLED":
			base.TTSEnabled = value
		case "CHICHI_ADVANCED_CRM_ENABLED":
			base.AdvancedCRMEnabled = value
		case "CHICHI_AI_COPILOT_ENABLED":
			base.AICopilotEnabled = value
		case "CHICHI_MCP_SERVER_ENABLED":
			base.MCPServerEnabled = value
		case "CHICHI_PAYMENT_ENABLED":
			base.PaymentEnabled = value
		case "CHICHI_BOOKING_ENABLED":
			base.BookingEnabled = value
		case "CHICHI_EVALUATION_ENABLED":
			base.EvaluationEnabled = value
		case "CHICHI_OPENTELEMETRY_ENABLED":
			base.OpenTelemetryEnabled = value
		}
	}
	return base
}

func featureOverrideStrings(overrides map[string]bool) map[string]string {
	out := make(map[string]string, len(overrides))
	for key, value := range overrides {
		if value {
			out[key] = "true"
		} else {
			out[key] = "false"
		}
	}
	return out
}

func disabledFeatureOverrides() map[string]string {
	out := make(map[string]string, len(featureFlagKeys))
	for _, key := range featureFlagKeys {
		out[key] = "false"
	}
	return out
}

// FeatureOverrides returns the encrypted dashboard overrides stored in
// chichi_settings. An empty map with revision "env" means env defaults apply.
func FeatureOverrides(ctx context.Context) (map[string]bool, string, error) {
	rows, err := db.Select[Setting](ctx, "select ciphertext,revision from chichi_settings where name=?", "features")
	if err != nil {
		return nil, "", err
	}
	if len(rows) == 0 {
		return map[string]bool{}, "env", nil
	}
	raw, err := crypt.DecryptString(ctx, rows[0].Ciphertext)
	if err != nil {
		return nil, "", err
	}
	stored := map[string]bool{}
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		return nil, "", err
	}
	overrides := map[string]bool{}
	for key, value := range stored {
		if IsFeatureFlag(key) {
			overrides[key] = value
		}
	}
	return overrides, rows[0].Revision, nil
}

// LoadFeatureState resolves effective flags from env defaults plus encrypted
// dashboard overrides. Locked installations ignore overrides.
func LoadFeatureState(ctx context.Context) (FeatureState, error) {
	base := baseServices(ctx)
	overrides, revision, err := FeatureOverrides(ctx)
	if err != nil {
		return FeatureState{}, err
	}
	state := FeatureState{
		Flags:     base.Features,
		Env:       base.Features,
		Overrides: overrides,
		Revision:  revision,
		Locked:    base.FeatureFlagsLocked,
	}
	if !state.Locked {
		state.Flags = applyFeatureFlagOverrides(base.Features, overrides)
	}
	return state, nil
}

// SaveFeatures stores only the flags that differ from env defaults, with
// optimistic revision locking. Toggling a flag back to its env default removes
// the override.
func SaveFeatures(ctx context.Context, desired map[string]bool, revision string) error {
	base := baseServices(ctx)
	if base.FeatureFlagsLocked {
		return ErrFeatureFlagsLocked
	}
	if len(desired) == 0 || len(desired) > 64 || len(revision) > 64 {
		return errors.New("invalid feature flags request")
	}
	envValues := featureFlagValues(base.Features)
	effective := make(map[string]bool, len(envValues))
	for key, value := range envValues {
		effective[key] = value
	}
	for key, value := range desired {
		if !IsFeatureFlag(key) {
			return fmt.Errorf("unknown feature flag %q", key)
		}
		effective[key] = value
	}
	for _, def := range FeatureFlagDefs {
		if !effective[def.Key] {
			continue
		}
		for _, required := range def.Requires {
			if !effective[required] {
				return &FeatureDependencyError{Key: def.Key, Requires: required}
			}
		}
	}
	overrides := map[string]bool{}
	for key, value := range effective {
		if value != envValues[key] {
			overrides[key] = value
		}
	}
	acquired, err := cache.Lock("chichi:settings:features", 15*time.Second).Run(ctx, func(ctx context.Context) error {
		_, current, err := FeatureOverrides(ctx)
		if err != nil {
			return err
		}
		if current != revision {
			return ErrFeatureFlagsRevision
		}
		if len(overrides) == 0 {
			if current == "env" {
				return nil
			}
			res, err := db.Exec(ctx, "delete from chichi_settings where name=? and revision=?", "features", current)
			if err != nil {
				return err
			}
			n, err := res.RowsAffected()
			if err != nil {
				return err
			}
			if n != 1 {
				return ErrFeatureFlagsRevision
			}
			return nil
		}
		raw, err := json.Marshal(overrides)
		if err != nil {
			return err
		}
		cipher, err := crypt.EncryptString(ctx, string(raw))
		if err != nil {
			return err
		}
		b := make([]byte, 16)
		if _, err := rand.Read(b); err != nil {
			return err
		}
		now := time.Now().UTC()
		nextRevision := hex.EncodeToString(b)
		if current == "env" {
			_, err = db.Exec(ctx, "insert into chichi_settings (name,ciphertext,revision,created_at,updated_at) values (?,?,?,?,?)", "features", cipher, nextRevision, now, now)
			return err
		}
		res, err := db.Exec(ctx, "update chichi_settings set ciphertext=?,revision=?,updated_at=? where name=? and revision=?", cipher, nextRevision, now, "features", current)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrFeatureFlagsRevision
		}
		return nil
	})
	if err != nil {
		return err
	}
	if !acquired {
		return ErrFeatureFlagsBusy
	}
	runtimeoptions.SetOverrides(featureOverrideStrings(overrides))
	return nil
}
