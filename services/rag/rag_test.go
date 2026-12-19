package rag

import (
	"context"
	"errors"
	"io"
	"math"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestStructureAwareChunking(t *testing.T) {
	content := "# Warranty\nIntro paragraph about coverage.\n\n## Table\n| SKU | Price |\n|---|---|\n| A-1 | 100 |\n| B-2 | 200 |\n\f# Returns\nReturn within 30 days.\n\n```go\nfmt.Println(\"keep\")\n```"
	doc := SourceDocument{ID: "doc-1", Workspace: "ws", KnowledgeBase: "kb", Source: "manual", Title: "Policy", Tags: []string{"policy"}, ACL: []string{"role:support"}, Content: content, CreatedAt: time.Now()}
	chunks, err := ChunkDocument(doc, ChunkOptions{MaxRunes: 500, OverlapRunes: 30, PreserveTables: true, PreservePages: true, PageAware: true})
	if err != nil {
		t.Fatal(err)
	}
	foundTable, foundPage2, foundCode := false, false, false
	for _, chunk := range chunks {
		if chunk.Workspace != "ws" || chunk.DocumentID != "doc-1" || chunk.ContentHash == "" || chunk.TokenEstimate == 0 {
			t.Fatalf("missing metadata: %#v", chunk)
		}
		if strings.Contains(chunk.Content, "| A-1 |") && strings.Contains(chunk.Content, "| B-2 |") {
			foundTable = true
			if chunk.BlockType != "table" || chunk.Page == nil || *chunk.Page != 1 {
				t.Fatalf("table chunk metadata: %#v", chunk)
			}
		}
		if strings.Contains(chunk.Content, "30 days") {
			foundPage2 = true
			if chunk.Page == nil || *chunk.Page != 2 {
				t.Fatalf("page metadata: %#v", chunk)
			}
		}
		if strings.Contains(chunk.Content, "fmt.Println") {
			foundCode = chunk.BlockType == "code"
		}
		if len([]rune(chunk.Content)) > 520 {
			t.Fatalf("chunk exceeded configured size: %d", len([]rune(chunk.Content)))
		}
	}
	if !foundTable || !foundPage2 || !foundCode {
		t.Fatalf("structure lost: table=%v page2=%v code=%v chunks=%#v", foundTable, foundPage2, foundCode, chunks)
	}
	long := strings.Repeat("sentence about warranty coverage and returns. ", 40)
	longChunks, err := ChunkDocument(SourceDocument{ID: "d2", Workspace: "ws", Source: "manual", Title: "Long", Content: long}, ChunkOptions{MaxRunes: 160, OverlapRunes: 30})
	if err != nil || len(longChunks) < 3 {
		t.Fatalf("long chunking: %d %v", len(longChunks), err)
	}
	for _, chunk := range longChunks {
		if len([]rune(chunk.Content)) > 190 {
			t.Fatalf("long chunk too big: %d", len([]rune(chunk.Content)))
		}
	}
	if _, err := ChunkDocument(SourceDocument{ID: "x", Workspace: "ws", Content: "text"}, ChunkOptions{MaxRunes: 10}); err == nil {
		t.Fatal("invalid chunk options accepted")
	}
}

type fakeEmbedder struct {
	meta EmbeddingMeta
	vec  map[string][]float32
}

func (f *fakeEmbedder) Meta() EmbeddingMeta { return f.meta }
func (f *fakeEmbedder) Embed(_ context.Context, inputs []string, _ string) ([][]float32, error) {
	out := make([][]float32, len(inputs))
	for i, input := range inputs {
		words := tokenize(input)
		vector := make([]float32, f.meta.Dimensions)
		for _, word := range words {
			if v, ok := f.vec[word]; ok {
				for j := range vector {
					vector[j] += v[j]
				}
			}
		}
		zero := true
		for _, value := range vector {
			if value != 0 {
				zero = false
			}
		}
		if zero {
			vector[0] = 1
		}
		out[i] = vector
	}
	return out, nil
}

func testIndex(t *testing.T) (*Index, *fakeEmbedder) {
	t.Helper()
	meta := EmbeddingMeta{Provider: "fake", Model: "embed-v1", Dimensions: 3}
	embedder := &fakeEmbedder{meta: meta, vec: map[string][]float32{"warranty": {1, 0, 0}, "return": {0, 1, 0}, "delivery": {0, 0, 1}}}
	index := NewIndex("ws", embedder)
	chunks := []Chunk{
		{ID: "c1", DocumentID: "d1", Workspace: "ws", Content: "Warranty covers manufacturing defects", Tags: []string{"policy"}, ACL: []string{"role:support"}, Status: "published", CreatedAt: time.Now()},
		{ID: "c2", DocumentID: "d1", Workspace: "ws", Content: "Return within thirty days", Tags: []string{"returns"}, ACL: []string{"role:support"}, Status: "published", CreatedAt: time.Now()},
		{ID: "c3", DocumentID: "d2", Workspace: "ws", Content: "Warranty secret admin note", Tags: []string{"policy"}, ACL: []string{"role:admin"}, Status: "published"},
	}
	vectors := [][]float32{{1, 0, 0}, {0, 1, 0}, {1, 0, 0}}
	if err := index.Add(chunks, vectors, meta); err != nil {
		t.Fatal(err)
	}
	return index, embedder
}

func TestHybridSearchMetadataFilteringAndRRF(t *testing.T) {
	index, _ := testIndex(t)
	ctx := context.Background()
	baseFilter := MetadataFilter{Workspace: "ws", ACL: []string{"role:support"}, Status: "published"}
	semantic, err := index.Search(ctx, "warranty", SearchOptions{Mode: ModeSemantic, TopK: 3, Filter: baseFilter})
	if err != nil || len(semantic.Results) == 0 || semantic.Results[0].Chunk.ID != "c1" || semantic.Results[0].SemanticScore <= 0 {
		t.Fatalf("semantic: %v %#v", err, semantic)
	}
	lexical, err := index.Search(ctx, "return days", SearchOptions{Mode: ModeLexical, TopK: 3, Filter: baseFilter})
	if err != nil || len(lexical.Results) == 0 || lexical.Results[0].Chunk.ID != "c2" {
		t.Fatalf("lexical: %v %#v", err, lexical)
	}
	hybrid, err := index.Search(ctx, "warranty return", SearchOptions{Mode: ModeHybrid, TopK: 2, Filter: baseFilter})
	if err != nil || len(hybrid.Results) != 2 || hybrid.Results[0].LexicalRank == 0 || hybrid.Results[0].SemanticRank == 0 {
		t.Fatalf("hybrid RRF: %v %#v", err, hybrid)
	}
	for _, result := range hybrid.Results {
		if result.Chunk.Workspace != "ws" || result.Chunk.Status != "published" {
			t.Fatalf("filter leaked: %#v", result.Chunk)
		}
	}
	// ACL/workspace are mandatory even when a caller forgets to set workspace.
	noACL, err := index.Search(ctx, "warranty", SearchOptions{Mode: ModeHybrid, Filter: MetadataFilter{Workspace: "ws"}})
	if err != nil || len(noACL.Results) != 0 {
		t.Fatalf("ACL failed: %v %#v", err, noACL.Results)
	}
	wrongWorkspace, err := index.Search(ctx, "warranty", SearchOptions{Mode: ModeHybrid, Filter: MetadataFilter{Workspace: "other", ACL: []string{"role:support"}}})
	if err != nil || len(wrongWorkspace.Results) != 0 {
		t.Fatalf("workspace isolation failed: %v %#v", err, wrongWorkspace.Results)
	}
	empty, err := index.Search(ctx, "warranty", SearchOptions{Mode: ModeSemantic, Filter: MetadataFilter{ACL: []string{"role:support"}}})
	if err != nil || len(empty.Results) != 1 || empty.Results[0].Chunk.Workspace != "ws" {
		t.Fatalf("default workspace filter: %v %#v", err, empty.Results)
	}
}

func TestEmbeddingCompatibilityRerankAndRewriteGuard(t *testing.T) {
	index, _ := testIndex(t)
	ctx := context.Background()
	badMeta := EmbeddingMeta{Provider: "other", Model: "embed-v2", Dimensions: 3}
	if err := index.Add([]Chunk{{ID: "x", DocumentID: "d", Workspace: "ws", Content: "x"}}, [][]float32{{1, 0, 0}}, badMeta); err == nil {
		t.Fatal("incompatible embedding space mixed")
	}
	rerankCalls := 0
	index.Reranker = rerankerFunc(func(_ context.Context, _ string, candidates []Result, topK int) ([]Result, error) {
		rerankCalls++
		out := append([]Result(nil), candidates...)
		for i := range out {
			out[i].Score = float64(len(out) - i)
		}
		return out, nil
	})
	if _, err := index.Search(ctx, "warranty return", SearchOptions{Mode: ModeHybrid, TopK: 2, Rerank: true, RerankPolicy: RerankPolicy{Always: true}, Filter: MetadataFilter{Workspace: "ws", ACL: []string{"role:support"}}}); err != nil {
		t.Fatal(err)
	}
	if rerankCalls != 1 {
		t.Fatalf("reranker not called: %d", rerankCalls)
	}
	index.Rewriter = rewriterFunc(func(context.Context, string, []string) (string, error) {
		return "warranty coverage", nil // drops quantity/date/currency constraints
	})
	original := "warranty for 2 items under IDR 500000 on 2026-12-31"
	res, err := index.Search(ctx, original, SearchOptions{Mode: ModeHybrid, Rewrite: true, Filter: MetadataFilter{Workspace: "ws", ACL: []string{"role:support"}}})
	if err != nil || res.RewriteApplied || res.UsedQuery != original || res.OriginalQuery != original {
		t.Fatalf("unsafe rewrite applied: %v %#v", err, res)
	}
	index.Rewriter = rewriterFunc(func(context.Context, string, []string) (string, error) {
		return original + " policy", nil
	})
	res, err = index.Search(ctx, original, SearchOptions{Mode: ModeLexical, Rewrite: true, Filter: MetadataFilter{Workspace: "ws", ACL: []string{"role:support"}}})
	if err != nil || !res.RewriteApplied || !strings.HasSuffix(res.UsedQuery, "policy") {
		t.Fatalf("safe rewrite not applied: %v %#v", err, res)
	}
	guard := RewriteQuery("budget IDR 1,000 for SKU-AB-12", "budget IDR 1000 for SKU-AB-12 please")
	if !guard.ConstraintsPreserved || !guard.Applied {
		t.Fatalf("normalized equivalent constraint wrongly rejected: %#v", guard)
	}
}

type rerankerFunc func(context.Context, string, []Result, int) ([]Result, error)

func (f rerankerFunc) Rerank(ctx context.Context, q string, c []Result, k int) ([]Result, error) {
	return f(ctx, q, c, k)
}

type rewriterFunc func(context.Context, string, []string) (string, error)

func (f rewriterFunc) Rewrite(ctx context.Context, q string, h []string) (string, error) {
	return f(ctx, q, h)
}

func TestRetrievalEvaluationMetrics(t *testing.T) {
	relevant := []string{"a", "b"}
	retrieved := []string{"b", "x", "a", "b"}
	if math.Abs(RecallAtK(relevant, retrieved, 2)-0.5) > 1e-9 {
		t.Fatal("recall")
	}
	if math.Abs(PrecisionAtK(relevant, retrieved, 2)-0.5) > 1e-9 {
		t.Fatal("precision")
	}
	if math.Abs(ReciprocalRank(relevant, retrieved)-1) > 1e-9 {
		t.Fatal("mrr")
	}
	wantNDCG := 1.0 / (1.0 + 1.0/math.Log2(3))
	if math.Abs(NDCGAtK(relevant, retrieved, 2)-wantNDCG) > 1e-9 {
		t.Fatalf("ndcg: %v want %v", NDCGAtK(relevant, retrieved, 2), wantNDCG)
	}
	if CitationCorrectness([]string{"a", "z"}, []string{"a", "b"}) != 0.5 {
		t.Fatal("citations")
	}
	if Groundedness("warranty covers defects", "warranty covers manufacturing defects") <= 0.6 {
		t.Fatal("groundedness")
	}
	report := EvaluateRetrieval([]RetrievalCase{{Relevant: relevant, Retrieved: retrieved, Citations: []string{"a", "z"}, Answer: "warranty covers defects", Evidence: "warranty covers manufacturing defects", Latency: 20 * time.Millisecond}}, 2)
	if report.Cases != 1 || report.RecallAtK != 0.5 || report.CitationAccuracy != 0.5 || report.AverageLatencyMS != 20 {
		t.Fatalf("report: %#v", report)
	}
}

type websiteTransport func(*http.Request) (*http.Response, error)

func (f websiteTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func htmlResponse(status int, contentType, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": []string{contentType}}, Body: io.NopCloser(strings.NewReader(body))}
}

func TestWebsiteCrawlBoundsAllowlistHashesAndRobots(t *testing.T) {
	fetcher, err := NewWebsiteFetcher(WebsiteConfig{AllowedHosts: []string{"example.com"}, MaxPages: 5, MaxDepth: 2, DisableRobots: true})
	if err != nil {
		t.Fatal(err)
	}
	requests := []string{}
	fetcher.transport = websiteTransport(func(r *http.Request) (*http.Response, error) {
		requests = append(requests, r.URL.String())
		switch r.URL.Path {
		case "/start":
			return htmlResponse(200, "text/html; charset=utf-8", `<html><head><title>Start</title><script>steal()</script></head><body><p>Hello warranty world</p><a href="/next">Next</a><a href="https://evil.example/steal">bad</a></body></html>`), nil
		case "/next":
			return htmlResponse(200, "text/html", `<html><head><title>Next</title></head><body><p>Returns policy page</p><a href="/start">loop</a></body></html>`), nil
		default:
			return htmlResponse(404, "text/html", "missing"), nil
		}
	})
	result, state, err := fetcher.Crawl(context.Background(), "https://example.com/start", nil)
	if err != nil || result.Status != "completed" || len(result.Pages) != 2 || len(result.Changed) != 2 {
		t.Fatalf("crawl: %v %#v", err, result)
	}
	if strings.Contains(result.Pages[0].Text, "steal()") || result.Pages[0].Title != "Start" || !strings.Contains(result.Pages[0].Text, "warranty world") {
		t.Fatalf("html extraction: %#v", result.Pages[0])
	}
	for _, reqURL := range requests {
		if !strings.HasPrefix(reqURL, "https://example.com/") {
			t.Fatalf("crawl escaped allowlist: %s", reqURL)
		}
	}
	// Incremental crawl reports unchanged and detects removed URLs.
	second, _, err := fetcher.Crawl(context.Background(), "https://example.com/start", state)
	if err != nil || len(second.Unchanged) != 2 || len(second.Changed) != 0 {
		t.Fatalf("incremental: %v %#v", err, second)
	}
	oldState := map[string]string{"https://example.com/start": state["https://example.com/start"], "https://example.com/old": "hash"}
	removed, _, err := fetcher.Crawl(context.Background(), "https://example.com/start", oldState)
	if err != nil || len(removed.Removed) != 1 || removed.Removed[0] != "https://example.com/old" {
		t.Fatalf("removed detection: %v %#v", err, removed.Removed)
	}
	// URL allowlist and SSRF protections.
	for _, invalid := range []string{"http://example.com/", "https://127.0.0.1/", "https://localhost/", "https://user:pass@example.com/", "https://example.com:8443/", "https://other.com/"} {
		if _, err := fetcher.ValidateURL(invalid); err == nil {
			t.Fatalf("unsafe URL accepted: %s", invalid)
		}
	}
	if publicAddr([]byte{127, 0, 0, 1}) || !publicAddr([]byte{8, 8, 8, 8}) {
		t.Fatal("public/private IP classification wrong")
	}
	if _, err := safeDialContext(context.Background(), "tcp", "localhost:443"); err == nil {
		t.Fatal("loopback dial accepted")
	}
}

func TestWebsiteRespectsRobotsAndPathPrefixes(t *testing.T) {
	fetcher, err := NewWebsiteFetcher(WebsiteConfig{AllowedHosts: []string{"example.com"}, MaxPages: 5, MaxDepth: 2})
	if err != nil {
		t.Fatal(err)
	}
	fetchedPrivate := false
	robotsFetched := false
	fetcher.transport = websiteTransport(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/robots.txt":
			robotsFetched = true
			return htmlResponse(200, "text/plain", "User-agent: *\nDisallow: /private\n"), nil
		case "/start":
			return htmlResponse(200, "text/html", `<p>Home</p><a href="/private">private</a><a href="/public-next">next</a>`), nil
		case "/private":
			fetchedPrivate = true
			return htmlResponse(200, "text/html", "<p>secret</p>"), nil
		default:
			return htmlResponse(200, "text/html", "<p>public page</p>"), nil
		}
	})
	result, _, err := fetcher.Crawl(context.Background(), "https://example.com/start", nil)
	if err != nil || !robotsFetched || fetchedPrivate || result.Skipped == 0 || len(result.Pages) < 1 {
		t.Fatalf("robots: %v robots=%v private=%v %#v", err, robotsFetched, fetchedPrivate, result)
	}
	prefixed, err := NewWebsiteFetcher(WebsiteConfig{AllowedHosts: []string{"example.com"}, AllowedPathPrefixes: []string{"/docs"}, DisableRobots: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := prefixed.ValidateURL("https://example.com/docs/a"); err != nil {
		t.Fatal(err)
	}
	if _, err := prefixed.ValidateURL("https://example.com/admin"); err == nil {
		t.Fatal("path prefix bypass")
	}
	if _, err := NewWebsiteFetcher(WebsiteConfig{AllowedHosts: []string{"example.com"}, MaxPages: 999}); err == nil {
		t.Fatal("page limit accepted")
	}
	if !errors.Is(context.Canceled, context.Canceled) {
		t.Fatal("unreachable")
	}
}
