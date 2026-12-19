// Package tokenizer resolves a conservative, model-aware token counter for a
// provider/model pair and applies deployment-safe context limits.
//
// No tokenizer vocabulary is bundled with ChiChi. Built-in counters are
// deterministic heuristics labelled "heuristic" or "conservative"; callers may
// register an exact counter for models where a verified tokenizer is
// available. Unknown models always use the conservative fallback.
package tokenizer

import (
	"errors"
	"regexp"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

type Confidence string

const (
	ConfidenceExact        Confidence = "exact"
	ConfidenceHeuristic    Confidence = "heuristic"
	ConfidenceConservative Confidence = "conservative"
)

// HardUnknownContextWindow bounds the configured budget for models whose
// verified context window is not known. It is deliberately below the largest
// configured budget so an over-optimistic operator setting cannot create an
// unbounded request against an unknown endpoint.
const HardUnknownContextWindow = 32000

// HardMaxRequestBytes is the largest serialized model request accepted by the
// runtime budget enforcement, even when token estimates would allow more.
const HardMaxRequestBytes = 10 * 1024 * 1024

var (
	ErrNoContextCapacity = errors.New("model context capacity is too small")
	ErrRequestTooLarge   = errors.New("model request exceeds configured payload limit")
)

// Counter is a deterministic token estimator/counter. Implementations must be
// safe for concurrent use.
type Counter struct {
	name                string
	confidence          Confidence
	safetyMarginPercent int
	fn                  func(string) int
}

func NewCounter(name string, confidence Confidence, safetyMarginPercent int, fn func(string) int) Counter {
	if strings.TrimSpace(name) == "" {
		name = "unnamed-counter"
	}
	if fn == nil {
		fn = fallbackCount
	}
	if confidence == "" {
		confidence = ConfidenceConservative
	}
	if safetyMarginPercent < 0 {
		safetyMarginPercent = 0
	}
	if safetyMarginPercent > 50 {
		safetyMarginPercent = 50
	}
	return Counter{name: name, confidence: confidence, safetyMarginPercent: safetyMarginPercent, fn: fn}
}

func (c Counter) Count(text string) int {
	if text == "" {
		return 0
	}
	fn := c.fn
	if fn == nil {
		fn = fallbackCount
	}
	n := fn(text)
	if n < 1 {
		n = 1
	}
	return n
}

func (c Counter) Name() string {
	if c.name == "" {
		return "unnamed-counter"
	}
	return c.name
}

func (c Counter) Confidence() string { return string(c.confidence) }

func (c Counter) SafetyMarginPercent() int { return c.safetyMarginPercent }

// Profile is a resolved tokenizer policy for one provider/model selection.
type Profile struct {
	Name                string     `json:"name"`
	Provider            string     `json:"provider"`
	Model               string     `json:"model"`
	Family              string     `json:"family"`
	Counter             Counter    `json:"-"`
	Confidence          Confidence `json:"confidence"`
	SafetyMarginPercent int        `json:"safety_margin_percent"`
	ContextWindow       int        `json:"context_window,omitempty"`
	MaxOutputTokens     int        `json:"max_output_tokens,omitempty"`
	LimitsSource        string     `json:"limits_source"`
	Source              string     `json:"source"`
}

func (p Profile) WithLimits(contextWindow, maxOutputTokens int, source string) Profile {
	if contextWindow > 0 {
		p.ContextWindow = contextWindow
		p.LimitsSource = source
	}
	if maxOutputTokens > 0 {
		p.MaxOutputTokens = maxOutputTokens
		if p.LimitsSource == "" {
			p.LimitsSource = source
		}
	}
	return p
}

// EffectiveTotal clamps a configured context budget to verified model limits
// (when present) and to the conservative unknown-model ceiling.
func (p Profile) EffectiveTotal(requested int) int {
	if requested <= 0 {
		requested = 12000
	}
	total := requested
	if p.ContextWindow > 0 && total > p.ContextWindow {
		total = p.ContextWindow
	}
	if p.ContextWindow <= 0 && total > HardUnknownContextWindow {
		total = HardUnknownContextWindow
	}
	if total < 256 {
		total = 256
	}
	return total
}

// SafetyMarginTokens returns the token allowance reserved for estimator error.
func (p Profile) SafetyMarginTokens(total int) int {
	margin := p.SafetyMarginPercent
	if margin <= 0 {
		margin = p.Counter.SafetyMarginPercent()
	}
	if margin <= 0 || total <= 0 {
		return 0
	}
	return (total*margin + 99) / 100
}

type familyParams struct {
	name                string
	confidence          Confidence
	wordDivisor         float64
	digitDivisor        float64
	nonASCIIBytesPerTok float64
	punctuationDivisor  float64
	whitespaceDivisor   float64
	safetyMarginPercent int
}

type entry struct {
	provider string
	pattern  *regexp.Regexp
	profile  Profile
}

// Registry resolves provider/model tokenizer profiles. Custom registrations
// take precedence over built-in heuristics.
type Registry struct {
	mu      sync.RWMutex
	entries []entry
}

func NewRegistry() *Registry { return &Registry{} }

// Register adds or replaces a provider/model profile. modelPattern is a Go
// regular expression matched against the normalized model string (and, for
// router-style identifiers, the segment after the final slash).
func (r *Registry) Register(provider, modelPattern string, counter Counter, contextWindow, maxOutputTokens int, source string) error {
	if r == nil {
		return errors.New("tokenizer registry is nil")
	}
	pattern := strings.TrimSpace(modelPattern)
	if pattern == "" {
		return errors.New("tokenizer model pattern required")
	}
	re, err := regexp.Compile("(?i)^(?:" + pattern + ")$")
	if err != nil {
		return errors.New("invalid tokenizer model pattern")
	}
	if counter.Name() == "" || counter.fn == nil {
		return errors.New("tokenizer counter required")
	}
	if contextWindow < 0 || maxOutputTokens < 0 || (contextWindow > 0 && maxOutputTokens >= contextWindow) {
		return errors.New("invalid tokenizer limits")
	}
	if strings.TrimSpace(source) == "" {
		source = "registered"
	}
	profile := Profile{
		Name:                counter.Name(),
		Provider:            strings.ToLower(strings.TrimSpace(provider)),
		Model:               pattern,
		Family:              "registered",
		Counter:             counter,
		Confidence:          Confidence(counter.Confidence()),
		SafetyMarginPercent: counter.SafetyMarginPercent(),
		ContextWindow:       contextWindow,
		MaxOutputTokens:     maxOutputTokens,
		LimitsSource:        source,
		Source:              source,
	}
	r.mu.Lock()
	// Newest registration wins; keep ordering deterministic by prepending.
	r.entries = append([]entry{{provider: profile.Provider, pattern: re, profile: profile}}, r.entries...)
	r.mu.Unlock()
	return nil
}

// Resolve returns the most specific registered profile, then a model-family
// built-in heuristic, then the conservative fallback. It never guesses a
// context window for an unknown model.
func (r *Registry) Resolve(provider, model string) Profile {
	provider = normalizeProvider(provider)
	model = strings.TrimSpace(model)
	lowerModel := strings.ToLower(model)
	baseModel := baseModelName(lowerModel)

	if r != nil {
		r.mu.RLock()
		for _, candidate := range r.entries {
			if candidate.provider != "" && candidate.provider != provider {
				continue
			}
			if candidate.pattern.MatchString(lowerModel) || (baseModel != lowerModel && candidate.pattern.MatchString(baseModel)) {
				profile := candidate.profile
				profile.Provider, profile.Model = provider, model
				r.mu.RUnlock()
				return profile
			}
		}
		r.mu.RUnlock()
	}
	return builtinProfile(provider, model, lowerModel, baseModel)
}

var defaultRegistry = NewRegistry()

func DefaultRegistry() *Registry { return defaultRegistry }

// Register adds a custom profile to the process-wide default registry.
func Register(provider, modelPattern string, counter Counter, contextWindow, maxOutputTokens int, source string) error {
	return defaultRegistry.Register(provider, modelPattern, counter, contextWindow, maxOutputTokens, source)
}

// Resolve resolves against the process-wide default registry.
func Resolve(provider, model string) Profile {
	return defaultRegistry.Resolve(provider, model)
}

// ResetDefault removes custom registrations from the default registry. It is
// intended for tests.
func ResetDefault() {
	defaultRegistry.mu.Lock()
	defaultRegistry.entries = nil
	defaultRegistry.mu.Unlock()
}

func normalizeProvider(provider string) string {
	provider = strings.ToLower(strings.TrimSpace(provider))
	switch provider {
	case "google", "gemini-api":
		return "gemini"
	case "openai-compatible", "openai_compatible", "compatible":
		return "openai_compatible"
	default:
		return provider
	}
}

func baseModelName(lower string) string {
	base := lower
	if index := strings.LastIndex(base, "/"); index >= 0 && index+1 < len(base) {
		base = base[index+1:]
	}
	if index := strings.Index(base, ":"); index > 0 {
		base = base[:index]
	}
	return base
}

func builtinProfile(provider, model, lower, base string) Profile {
	family := inferFamily(provider, lower, base)
	params := paramsForFamily(family)
	counter := NewCounter("tokenizer:"+params.name, params.confidence, params.safetyMarginPercent, func(text string) int {
		return estimateWithParams(text, params)
	})
	return Profile{
		Name:                counter.Name(),
		Provider:            provider,
		Model:               model,
		Family:              family,
		Counter:             counter,
		Confidence:          params.confidence,
		SafetyMarginPercent: params.safetyMarginPercent,
		LimitsSource:        "not-configured",
		Source:              "built-in-" + string(params.confidence),
	}
}

func inferFamily(provider, lower, base string) string {
	if provider == "openai" || hasAnyPrefix(base, "gpt-", "chatgpt-", "o1", "o3", "o4", "text-embedding", "davinci", "babbage") {
		return "openai"
	}
	if provider == "gemini" || strings.HasPrefix(base, "gemini-") || strings.HasPrefix(base, "models/gemini-") {
		return "gemini"
	}
	if provider == "openrouter" {
		switch {
		case hasAnyPrefix(base, "gpt-", "chatgpt-", "o1", "o3", "o4"):
			return "openai"
		case strings.HasPrefix(base, "gemini-"):
			return "gemini"
		case strings.HasPrefix(base, "claude-"):
			return "anthropic"
		case hasAnyPrefix(base, "llama-", "llama3", "llama2", "meta-llama"):
			return "meta"
		case strings.HasPrefix(base, "qwen"), strings.HasPrefix(base, "qwq"):
			return "qwen"
		case hasAnyPrefix(base, "mistral", "mixtral", "codestral", "devstral"):
			return "mistral"
		case strings.HasPrefix(base, "deepseek"):
			return "deepseek"
		default:
			return "openrouter"
		}
	}
	if provider == "ollama" {
		return "ollama"
	}
	if provider == "openai_compatible" || provider == "custom" {
		return "compatible"
	}
	if hasAnyPrefix(base, "claude-") {
		return "anthropic"
	}
	if hasAnyPrefix(base, "llama", "mistral", "mixtral", "gemma", "phi-", "qwen", "deepseek") {
		return "ollama"
	}
	_ = lower
	return "unknown"
}

func hasAnyPrefix(value string, prefixes ...string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(value, prefix) {
			return true
		}
	}
	return false
}

func paramsForFamily(family string) familyParams {
	switch family {
	case "openai":
		return familyParams{name: "openai-family-estimate", confidence: ConfidenceHeuristic, wordDivisor: 4, digitDivisor: 2, nonASCIIBytesPerTok: 2, punctuationDivisor: 1, whitespaceDivisor: 4, safetyMarginPercent: 10}
	case "gemini":
		return familyParams{name: "gemini-family-estimate", confidence: ConfidenceHeuristic, wordDivisor: 4, digitDivisor: 2, nonASCIIBytesPerTok: 2, punctuationDivisor: 1, whitespaceDivisor: 4, safetyMarginPercent: 10}
	case "anthropic":
		return familyParams{name: "anthropic-family-estimate", confidence: ConfidenceHeuristic, wordDivisor: 4, digitDivisor: 2, nonASCIIBytesPerTok: 2, punctuationDivisor: 1, whitespaceDivisor: 4, safetyMarginPercent: 12}
	case "meta", "qwen", "mistral", "deepseek", "ollama":
		return familyParams{name: "local-model-estimate", confidence: ConfidenceHeuristic, wordDivisor: 3.5, digitDivisor: 1.75, nonASCIIBytesPerTok: 1.75, punctuationDivisor: 1, whitespaceDivisor: 4, safetyMarginPercent: 15}
	case "openrouter":
		return familyParams{name: "openrouter-conservative", confidence: ConfidenceConservative, wordDivisor: 3, digitDivisor: 1.5, nonASCIIBytesPerTok: 1.5, punctuationDivisor: 1, whitespaceDivisor: 3, safetyMarginPercent: 18}
	case "compatible":
		return familyParams{name: "compatible-conservative", confidence: ConfidenceConservative, wordDivisor: 3, digitDivisor: 1.5, nonASCIIBytesPerTok: 1.5, punctuationDivisor: 1, whitespaceDivisor: 3, safetyMarginPercent: 18}
	default:
		return familyParams{name: "unknown-conservative", confidence: ConfidenceConservative, wordDivisor: 2.5, digitDivisor: 1.25, nonASCIIBytesPerTok: 1.25, punctuationDivisor: 1, whitespaceDivisor: 2, safetyMarginPercent: 20}
	}
}

func fallbackCount(text string) int {
	return estimateWithParams(text, paramsForFamily("unknown"))
}

func estimateWithParams(text string, p familyParams) int {
	if text == "" {
		return 0
	}
	raw := 0
	runes := []rune(text)
	for i := 0; i < len(runes); {
		r := runes[i]
		switch {
		case unicode.IsSpace(r):
			start := i
			for i < len(runes) && unicode.IsSpace(runes[i]) {
				i++
			}
			raw += scaledCount(i-start, p.whitespaceDivisor)
		case r < utf8.RuneSelf && (unicode.IsLetter(r) || r == '_'):
			start := i
			for i < len(runes) && runes[i] < utf8.RuneSelf && (unicode.IsLetter(runes[i]) || runes[i] == '_') {
				i++
			}
			raw += scaledCount(i-start, p.wordDivisor)
		case r < utf8.RuneSelf && unicode.IsDigit(r):
			start := i
			for i < len(runes) && runes[i] < utf8.RuneSelf && unicode.IsDigit(runes[i]) {
				i++
			}
			raw += scaledCount(i-start, p.digitDivisor)
		case r >= utf8.RuneSelf && unicode.IsLetter(r):
			// Non-ASCII scripts commonly split into several byte-level tokens.
			raw += nonASCIICount(r, p.nonASCIIBytesPerTok)
			i++
		case r >= utf8.RuneSelf:
			raw += nonASCIICount(r, p.nonASCIIBytesPerTok)
			i++
		default:
			// JSON, source code and URLs are punctuation-heavy. Counting each
			// symbol conservatively prevents budget surprises.
			raw += scaledCount(1, p.punctuationDivisor)
			i++
		}
	}
	if raw < 1 {
		raw = 1
	}
	if p.safetyMarginPercent > 0 {
		raw += (raw*p.safetyMarginPercent + 99) / 100
	}
	return raw
}

func scaledCount(units int, divisor float64) int {
	if units <= 0 {
		return 0
	}
	if divisor <= 0 {
		return units
	}
	// All built-in divisors are simple finite values; use integer arithmetic
	// where possible to avoid floating-point drift.
	count := int(float64(units)/divisor + 0.999999)
	if count < 1 {
		count = 1
	}
	return count
}

func nonASCIICount(r rune, bytesPerToken float64) int {
	size := utf8.RuneLen(r)
	if size <= 0 {
		size = 1
	}
	count := scaledCount(size, bytesPerToken)
	if count < 1 {
		count = 1
	}
	return count
}

// SmallerPatterns returns registered model patterns for diagnostics.
func (r *Registry) RegisteredProfiles() []Profile {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Profile, 0, len(r.entries))
	for _, candidate := range r.entries {
		out = append(out, candidate.profile)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
