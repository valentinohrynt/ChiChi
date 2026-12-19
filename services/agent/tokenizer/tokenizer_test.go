package tokenizer

import (
	"strings"
	"testing"
)

func TestRegistryResolvesProviderAndModelFamilies(t *testing.T) {
	registry := NewRegistry()
	cases := []struct {
		provider string
		model    string
		family   string
	}{
		{"openai", "gpt-4.1-mini", "openai"},
		{"gemini", "gemini-2.5-flash", "gemini"},
		{"openrouter", "openai/gpt-4o", "openai"},
		{"openrouter", "google/gemini-2.5-pro", "gemini"},
		{"openrouter", "anthropic/claude-3.7-sonnet", "anthropic"},
		{"ollama", "llama3.2:latest", "ollama"},
		{"openai_compatible", "vendor/custom", "compatible"},
		{"unknown-provider", "some-model", "unknown"},
	}
	for _, tc := range cases {
		profile := registry.Resolve(tc.provider, tc.model)
		if profile.Family != tc.family || profile.Counter.Count("hello world") == 0 {
			t.Fatalf("%s/%s resolved to %#v", tc.provider, tc.model, profile)
		}
		if profile.Confidence == ConfidenceExact {
			t.Fatalf("built-in heuristic falsely claimed exact tokenization: %#v", profile)
		}
		if profile.SafetyMarginPercent <= 0 {
			t.Fatalf("heuristic lacks safety margin: %#v", profile)
		}
		if profile.ContextWindow != 0 || profile.MaxOutputTokens != 0 {
			t.Fatalf("registry guessed unknown limits: %#v", profile)
		}
	}
}

func TestRegisteredExactCounterAndVerifiedLimitsTakePrecedence(t *testing.T) {
	registry := NewRegistry()
	exact := NewCounter("exact-test", ConfidenceExact, 0, func(text string) int {
		return len([]rune(text)) // deliberately distinguishable test counter
	})
	if err := registry.Register("openai", `gpt-4o`, exact, 128000, 16384, "verified-test-metadata"); err != nil {
		t.Fatal(err)
	}
	profile := registry.Resolve("openai", "gpt-4o")
	if profile.Confidence != ConfidenceExact || profile.Counter.Count("abcde") != 5 ||
		profile.ContextWindow != 128000 || profile.MaxOutputTokens != 16384 || profile.LimitsSource != "verified-test-metadata" {
		t.Fatalf("exact profile not resolved: %#v", profile)
	}
	if got := profile.EffectiveTotal(200000); got != 128000 {
		t.Fatalf("verified context window not enforced: %d", got)
	}
	if got := profile.EffectiveTotal(12000); got != 12000 {
		t.Fatalf("configured budget below verified window was inflated: %d", got)
	}
}

func TestUnknownModelUsesConservativeCapAndFallback(t *testing.T) {
	profile := Resolve("mystery", "future-model")
	if profile.Confidence != ConfidenceConservative || profile.ContextWindow != 0 {
		t.Fatalf("unknown model not conservative: %#v", profile)
	}
	if got := profile.EffectiveTotal(200000); got != HardUnknownContextWindow {
		t.Fatalf("unknown context cap not applied: %d", got)
	}
	sample := `{"order":"INV-99","items":[{"sku":"A-1","qty":2}],"note":"Mohon kirim besok"}`
	conservative := profile.Counter.Count(sample)
	specific := Resolve("openai", "gpt-4o").Counter.Count(sample)
	if conservative <= specific {
		t.Fatalf("unknown fallback should be more conservative: fallback=%d specific=%d", conservative, specific)
	}
	if conservative <= len([]rune(sample))/4 {
		t.Fatalf("fallback retained unsafe four-runes approximation: %d", conservative)
	}
}

func TestCountersHandleUnicodeJSONCodeAndIndonesianDeterministically(t *testing.T) {
	samples := []string{
		"Pelanggan ingin mengubah alamat pengiriman ke Jakarta Selatan.",
		`{"a":1,"b":[true,false,null],"nested":{"value":"数据"}}`,
		"func main() {\n\tfmt.Println(\"hello\", 42)\n}\n",
		"Terima kasih 🙏 — pesanan Anda sedang diproses.",
		strings.Repeat("abc123", 50),
	}
	for _, name := range []string{"openai", "gemini", "openrouter", "openai_compatible", "unknown"} {
		profile := Resolve(name, "model")
		for _, sample := range samples {
			first := profile.Counter.Count(sample)
			second := profile.Counter.Count(sample)
			if first < 1 || first != second {
				t.Fatalf("%s counter not deterministic/positive: %d %d", name, first, second)
			}
		}
		if profile.Counter.Count("") != 0 {
			t.Fatalf("%s empty text counted as tokens", name)
		}
		short := profile.Counter.Count("hi")
		long := profile.Counter.Count(strings.Repeat("hi ", 100))
		if long <= short {
			t.Fatalf("%s count did not grow with text: short=%d long=%d", name, short, long)
		}
	}
}

func TestRegistryRegistrationValidationAndReset(t *testing.T) {
	ResetDefault()
	t.Cleanup(ResetDefault)
	if err := Register("openai", "[bad", NewCounter("x", ConfidenceExact, 0, nil), 0, 0, "test"); err == nil {
		t.Fatal("invalid pattern accepted")
	}
	if err := Register("openai", "gpt-x", NewCounter("x", ConfidenceExact, 0, nil), 1000, 1000, "test"); err == nil {
		t.Fatal("invalid context/output limits accepted")
	}
	if err := Register("openai", "gpt-x", NewCounter("custom", ConfidenceExact, 0, func(string) int { return 1 }), 0, 0, "test"); err != nil {
		t.Fatal(err)
	}
	if got := DefaultRegistry().Resolve("openai", "gpt-x").Name; got != "custom" {
		t.Fatalf("default registration not resolved: %q", got)
	}
	ResetDefault()
	if got := DefaultRegistry().Resolve("openai", "gpt-x").Name; got == "custom" {
		t.Fatal("ResetDefault did not clear registrations")
	}
}
