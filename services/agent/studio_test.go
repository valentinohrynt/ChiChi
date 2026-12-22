package agent

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestStudioRouting(t *testing.T) {
	s := StudioConfig{Default: "general", Gateways: map[string]string{"ig": "support"}, Agents: []Profile{{ID: "general", Name: "General", Delegates: []string{"support"}}, {ID: "support", Name: "Support"}}}
	if e := s.Validate(); e != nil {
		t.Fatal(e)
	}
	if s.Select("ig").Current.ID != "support" || s.Select("wa").Current.ID != "general" {
		t.Fatal("routing")
	}
	s.Default = ""
	if s.Select("wa") != nil {
		t.Fatal("legacy fallback")
	}
	s.Agents[0].Delegates = []string{"missing"}
	if s.Validate() == nil {
		t.Fatal("unknown delegation allowed")
	}
}

func TestDocumentRanking(t *testing.T) {
	e := rankDocument("Policy", strings.Repeat("other ", 170)+"Warranty replacement policy applies.", "warranty replacement")
	if len(e) == 0 || e[0].Score != 2 {
		t.Fatal(e)
	}
	if len(rankDocument("Policy", "unrelated content", "warranty")) != 0 {
		t.Fatal("irrelevant result")
	}
}

func TestExtractText(t *testing.T) {
	s, e := ExtractDocument(context.Background(), "policy.txt", base64.StdEncoding.EncodeToString([]byte("Warranty terms.")))
	if e != nil || s != "Warranty terms." {
		t.Fatal(s, e)
	}
	if _, e = ExtractDocument(context.Background(), "bad.exe", base64.StdEncoding.EncodeToString([]byte("bad"))); e == nil {
		t.Fatal("unsupported format accepted")
	}
}

func TestProviderOverrideAndSecretRedaction(t *testing.T) {
	base := Config{Provider: "openrouter", Model: "vendor/default", Key: "global"}
	p := Profile{Provider: "gemini", Model: "gemini-test", Key: "private", Commerce: true, RestrictTools: true, Tools: []string{"get_knowledge"}}
	c, e := p.ModelConfig(base)
	if e != nil || c.Provider != "gemini" || c.Key != "private" {
		t.Fatal("provider config")
	}
	if p.AllowsTool("prepare_business_request") || !p.AllowsTool("get_knowledge") {
		t.Fatal("tool permissions")
	}
	p.Key = ""
	if _, e = p.ModelConfig(base); e == nil {
		t.Fatal("global key leaked to another provider")
	}
	s := StudioConfig{Agents: []Profile{{ID: "a", Provider: "gemini", Key: "secret"}}}
	pub := s.Public()
	if pub.Agents[0].Key != "" || !pub.Agents[0].HasKey || s.Agents[0].Key != "secret" {
		t.Fatal("redaction")
	}
	pub.MergeKeys(s)
	if pub.Agents[0].Key != "secret" {
		t.Fatal("key preservation")
	}
}

func TestRuntimeSelectionNormalizesToADK(t *testing.T) {
	s := StudioConfig{
		Default:        "a",
		DefaultRuntime: "native",
		Agents: []Profile{
			{ID: "a", Name: "A", Runtime: "native"},
			{ID: "b", Name: "B", Runtime: "adk"},
			{ID: "c", Name: "C", Runtime: "google_adk"},
		},
	}
	if err := normalizeStudioConfig(&s); err != nil {
		t.Fatal(err)
	}
	if s.DefaultRuntime != "" || s.Agents[0].Runtime != "" || s.Agents[1].Runtime != "" || s.Agents[2].Runtime != "" {
		t.Fatalf("legacy runtime fields were not normalized: %#v", s)
	}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	bad := StudioConfig{Agents: []Profile{{ID: "a", Name: "A", Runtime: "unknown-engine"}}}
	if err := normalizeStudioConfig(&bad); err == nil {
		t.Fatal("unknown runtime was accepted")
	}
	if err := bad.Validate(); err == nil {
		t.Fatal("unknown runtime passed validation")
	}
	normalized, err := NormalizeStudioRuntime(&StudioRuntime{Config: s, Current: Profile{ID: "a", Runtime: "native"}})
	if err != nil || normalized.Current.Runtime != "" {
		t.Fatalf("studio runtime normalization failed: %v %#v", err, normalized)
	}
}

func TestEmbeddingVectorCodec(t *testing.T) {
	v := make([]float32, embeddingSize)
	v[0] = 3
	v[1] = 4
	if !normalizeVector(v) {
		t.Fatal("invalid vector")
	}
	r, e := readVector(vectorBytes(v))
	if e != nil || similarity(v, r) < 0.999 {
		t.Fatal("vector codec", e)
	}
	if _, e = readVector("bad"); e == nil {
		t.Fatal("invalid encoding accepted")
	}
}

type embedTransport func(*http.Request) (*http.Response, error)

func (f embedTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDocumentEmbeddingContract(t *testing.T) {
	c := DocumentEmbedding{Key: "synthetic", Model: "voyage-test", transport: embedTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api.voyageai.com" || r.Header.Get("Authorization") != "Bearer synthetic" {
			t.Fatal("unexpected embedding route")
		}
		var p struct {
			InputType string `json:"input_type"`
			Inputs    []json.RawMessage
		}
		if json.NewDecoder(r.Body).Decode(&p) != nil || p.InputType != "query" || len(p.Inputs) != 1 {
			t.Fatal("invalid embedding request")
		}
		v := make([]float32, embeddingSize)
		v[0] = 2
		b, _ := json.Marshal(map[string]any{"data": []any{map[string]any{"index": 0, "embedding": v}}})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(b))), Header: make(http.Header)}, nil
	})}
	v, e := c.embed(context.Background(), []string{"question"}, true)
	if e != nil || len(v) != 1 || v[0][0] != 1 {
		t.Fatal(e)
	}
}
