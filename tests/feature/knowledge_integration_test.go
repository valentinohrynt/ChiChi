package feature_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"app/services/agent"
	"app/services/gateways"
	"app/services/knowledge"
	"app/services/observability"
	"app/services/rag"
	"app/services/vector"
	"app/tests"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
)

func TestAdvancedKnowledgeHybridACLAndReplacement(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"CHICHI_ADVANCED_RAG_ENABLED": "true"}))
	ctx := client.Context()
	supportDoc := rag.SourceDocument{
		ID: "doc-support", Workspace: "default", KnowledgeBase: "support", Source: "manual:policy",
		Title: "Refund Policy", Status: "published", Language: "en", Tags: []string{"billing"},
		ACL: []string{"role:support"}, Metadata: map[string]any{"category": "policy"},
		Content: "# Refunds\nRefund policy allows refunds within 30 days.\n\n| Region | Days |\n| ID | 30 |\n\n## Exceptions\nCustom orders are final.",
	}
	if count, _, err := knowledge.SaveDocument(ctx, supportDoc, rag.ChunkOptions{}, nil); err != nil || count < 2 {
		t.Fatalf("save support doc: %d %v", count, err)
	}
	publicDoc := rag.SourceDocument{
		ID: "doc-public", Workspace: "default", KnowledgeBase: "support", Source: "manual:public",
		Title: "Public FAQ", Status: "published", Language: "en",
		Content: "Refund policy frequently asked questions. Refund requests use the contact form.",
	}
	if _, _, err := knowledge.SaveDocument(ctx, publicDoc, rag.ChunkOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	otherWorkspace := rag.SourceDocument{
		ID: "doc-other", Workspace: "other", Source: "manual:other", Title: "Other Refund",
		Status: "published", Content: "Refund policy in another workspace.",
	}
	if _, _, err := knowledge.SaveDocument(ctx, otherWorkspace, rag.ChunkOptions{}, nil); err != nil {
		t.Fatal(err)
	}

	authorized, err := knowledge.Search(ctx, knowledge.SearchRequest{
		Workspace: "default", Query: "refund policy", Mode: rag.ModeLexical, TopK: 5,
		Filter: rag.MetadataFilter{Workspace: "default", ACL: []string{"role:support"}},
	})
	if err != nil || len(authorized.Chunks) == 0 {
		t.Fatalf("authorized search: %v %#v", err, authorized)
	}
	if !strings.Contains(authorized.Evidence, "Source: Refund Policy") {
		t.Fatalf("ACL-authorized search omitted restricted result: %s", authorized.Evidence)
	}
	unauthorized, err := knowledge.Search(ctx, knowledge.SearchRequest{
		Workspace: "default", Query: "refund policy", Mode: rag.ModeLexical,
	})
	if err != nil || len(unauthorized.Chunks) != 1 || unauthorized.Chunks[0].DocumentID != "doc-public" {
		t.Fatalf("restricted chunks leaked without ACL: %v %#v", err, unauthorized.Chunks)
	}
	wrongWorkspace, err := knowledge.Search(ctx, knowledge.SearchRequest{Workspace: "other", Query: "refund", Mode: rag.ModeLexical})
	if err != nil || len(wrongWorkspace.Chunks) == 0 || wrongWorkspace.Chunks[0].DocumentID != "doc-other" {
		t.Fatalf("workspace isolation failed: %v %#v", err, wrongWorkspace.Chunks)
	}
	tagged, err := knowledge.Search(ctx, knowledge.SearchRequest{
		Workspace: "default", Query: "refund", Mode: rag.ModeLexical,
		Filter: rag.MetadataFilter{Workspace: "default", ACL: []string{"role:support"}, Tags: []string{"billing"}, Categories: []string{"policy"}},
	})
	if err != nil || len(tagged.Chunks) == 0 || tagged.Chunks[0].DocumentID != "doc-support" {
		t.Fatalf("metadata filter failed: %v %#v", err, tagged.Chunks)
	}
	reranked, err := knowledge.Search(ctx, knowledge.SearchRequest{
		Workspace: "default", Query: "refund policy", Mode: rag.ModeLexical, Rerank: true,
		RerankPolicy: rag.RerankPolicy{Always: true},
		Filter:       rag.MetadataFilter{Workspace: "default", ACL: []string{"role:support"}},
	})
	if err != nil || !reranked.Response.Reranked {
		t.Fatalf("optional rerank not applied: %v %#v", err, reranked.Response)
	}
	// Replacing a document removes stale chunks while preserving other docs.
	supportDoc.Content = "# Refund Policy\nUpdated refund policy now allows 45 days."
	if _, _, err := knowledge.SaveDocument(ctx, supportDoc, rag.ChunkOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	old, err := knowledge.Search(ctx, knowledge.SearchRequest{
		Workspace: "default", Query: "custom exceptions", Mode: rag.ModeLexical,
		Filter: rag.MetadataFilter{Workspace: "default", ACL: []string{"role:support"}},
	})
	if err != nil || len(old.Chunks) != 0 {
		t.Fatalf("stale chunks remained after replacement: %v %#v", err, old.Chunks)
	}
	updated, err := knowledge.Search(ctx, knowledge.SearchRequest{
		Workspace: "default", Query: "45 days", Mode: rag.ModeLexical,
		Filter: rag.MetadataFilter{Workspace: "default", ACL: []string{"role:support"}},
	})
	if err != nil || len(updated.Chunks) == 0 || !strings.Contains(updated.Evidence, "45 days") {
		t.Fatalf("updated chunks missing: %v %#v", err, updated)
	}
}

type fakeWebsiteCrawler struct {
	result rag.CrawlResult
	state  map[string]string
	err    error
}

func (f *fakeWebsiteCrawler) ValidateURL(raw string) (*url.URL, error) { return url.Parse(raw) }
func (f *fakeWebsiteCrawler) Crawl(context.Context, string, map[string]string) (rag.CrawlResult, map[string]string, error) {
	return f.result, f.state, f.err
}

func TestWebsiteKnowledgeIncrementalSyncAndRemoval(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"CHICHI_ADVANCED_RAG_ENABLED":      "true",
		"CHICHI_WEBSITE_KNOWLEDGE_ENABLED": "true",
	}))
	ctx := client.Context()
	source, err := knowledge.SaveWebsiteSource(ctx, knowledge.WebsiteSource{
		ID: "docs-site", Workspace: "default", KnowledgeBase: "docs", SeedURL: "https://example.com/docs",
		AllowedHosts: []string{"example.com"}, AllowedPathPrefixes: []string{"/docs"},
		MaxPages: 4, MaxDepth: 2, TimeoutMS: 8000, MaxBytesPerPage: 2 * 1024 * 1024,
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	pageURL := "https://example.com/docs/shipping"
	now := time.Now().UTC()
	first := &fakeWebsiteCrawler{
		result: rag.CrawlResult{Status: "completed", Changed: []string{pageURL}, Pages: []rag.Page{{URL: pageURL, Title: "Shipping", Text: "Shipping policy delivers in two days.", ContentHash: "h1", StatusCode: 200, FetchedAt: now}}},
		state:  map[string]string{pageURL: "h1"},
	}
	result, err := knowledge.SyncWebsiteSourceWith(ctx, "default", "docs-site", first, nil)
	if err != nil || result.Status != "completed" || result.Pages != 1 || result.Indexed != 1 {
		t.Fatalf("first website sync: %v %#v", err, result)
	}
	urls, err := knowledge.WebsitePageSources(ctx, "default", "docs-site")
	if err != nil || len(urls) != 1 || urls[0] != "website:"+pageURL {
		t.Fatalf("website page sources: %v %#v", err, urls)
	}
	found, err := knowledge.Search(ctx, knowledge.SearchRequest{
		Workspace: "default", Query: "shipping delivers", Mode: rag.ModeLexical,
		Filter: rag.MetadataFilter{Workspace: "default", Sources: urls},
	})
	if err != nil || len(found.Chunks) == 0 || !strings.Contains(found.Evidence, "two days") {
		t.Fatalf("website indexed search: %v %#v", err, found)
	}
	// Unchanged pages are not re-indexed.
	unchanged := &fakeWebsiteCrawler{result: rag.CrawlResult{Status: "completed", Unchanged: []string{pageURL}}, state: map[string]string{pageURL: "h1"}}
	result, err = knowledge.SyncWebsiteSourceWith(ctx, "default", "docs-site", unchanged, nil)
	if err != nil || result.Pages != 1 || result.Indexed != 0 || len(result.Unchanged) != 1 {
		t.Fatalf("unchanged website sync: %v %#v", err, result)
	}
	// Changed content replaces the page chunks.
	changed := &fakeWebsiteCrawler{
		result: rag.CrawlResult{Status: "completed", Changed: []string{pageURL}, Pages: []rag.Page{{URL: pageURL, Title: "Shipping", Text: "Shipping policy delivers in five days.", ContentHash: "h2", StatusCode: 200, FetchedAt: now}}},
		state:  map[string]string{pageURL: "h2"},
	}
	result, err = knowledge.SyncWebsiteSourceWith(ctx, "default", "docs-site", changed, nil)
	if err != nil || result.Indexed != 1 {
		t.Fatalf("changed website sync: %v %#v", err, result)
	}
	updated, err := knowledge.Search(ctx, knowledge.SearchRequest{Workspace: "default", Query: "five days", Mode: rag.ModeLexical})
	if err != nil || len(updated.Chunks) == 0 || !strings.Contains(updated.Evidence, "five days") {
		t.Fatalf("changed page not indexed: %v %#v", err, updated)
	}
	old, err := knowledge.Search(ctx, knowledge.SearchRequest{Workspace: "default", Query: "two", Mode: rag.ModeLexical})
	if err != nil || len(old.Chunks) != 0 {
		t.Fatalf("old website content remained: %v %#v", err, old.Chunks)
	}
	// Removed pages are de-indexed and their documents deleted.
	removed := &fakeWebsiteCrawler{result: rag.CrawlResult{Status: "completed"}, state: map[string]string{}}
	result, err = knowledge.SyncWebsiteSourceWith(ctx, "default", "docs-site", removed, nil)
	if err != nil || result.Pages != 0 || len(result.Removed) != 1 {
		t.Fatalf("removed website sync: %v %#v", err, result)
	}
	urls, err = knowledge.WebsitePageSources(ctx, "default", "docs-site")
	if err != nil || len(urls) != 0 {
		t.Fatalf("removed pages still active: %v %#v", err, urls)
	}
	remaining, err := knowledge.Search(ctx, knowledge.SearchRequest{Workspace: "default", Query: "five days", Mode: rag.ModeLexical})
	if err != nil || len(remaining.Chunks) != 0 {
		t.Fatalf("removed page document still searchable: %v %#v", err, remaining)
	}
	// Disabled flag blocks sync.
	disabled := tests.New(t)
	if _, err := knowledge.SyncWebsiteSourceWith(disabled.Context(), "default", "docs-site", removed, nil); err == nil {
		t.Fatal("website sync succeeded while feature disabled")
	}
	if source.Revision == "" {
		t.Fatal("website source revision missing")
	}
}

func sequenceToolServer(t *testing.T, calls *atomic.Int64, replies []string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		index := int(calls.Add(1)) - 1
		if index >= len(replies) {
			http.Error(w, "unexpected extra call", http.StatusInternalServerError)
			return
		}
		toolName, args := "respond", map[string]any{"reply": replies[index]}
		if index == 0 {
			toolName, args = "search_documents", map[string]any{"query": replies[index]}
		} else {
			toolName, args = "answer_documents", map[string]any{"reply": replies[index], "ids": []string{"result_1"}}
		}
		encodedArgs, _ := json.Marshal(args)
		response := map[string]any{
			"model": "test-model",
			"choices": []any{map[string]any{
				"finish_reason": "tool_calls",
				"message": map[string]any{"role": "assistant", "content": nil, "tool_calls": []any{map[string]any{
					"id": "call_" + strconv.Itoa(index+1), "type": "function",
					"function": map[string]any{"name": toolName, "arguments": string(encodedArgs)},
				}}},
			}},
			"usage": map[string]any{"prompt_tokens": 10, "completion_tokens": 4},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(response)
	}))
}

func runAgentAdvancedRetrieval(t *testing.T, env map[string]string) (agent.Outcome, []observability.Trace) {
	t.Helper()
	client := tests.New(t, laraveltest.Env(env))
	ctx := client.Context()
	docID, err := agent.SaveDocument(ctx, "Warranty Policy", "# Warranty\nWarranty replacement policy covers defects for 30 days.")
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int64
	server := sequenceToolServer(t, &calls, []string{"warranty", "Warranty applies for 30 days."})
	defer server.Close()
	saveProviderFixture(t, ctx, "rag-provider", server.URL, "secret", "test-model")
	studio := agent.StudioConfig{Default: "support", Agents: []agent.Profile{{
		ID: "support", Name: "Support", ProviderID: "rag-provider", Documents: []string{docID}, Retrieval: "lexical",
	}}}
	if err := agent.SaveStudio(ctx, studio, "env"); err != nil {
		t.Fatal(err)
	}
	outcome, err := agent.RunDetailed(ctx, agent.Config{}, "warranty question", nil, "", agent.RunOptions{
		Studio: &agent.StudioRuntime{Config: studio, Current: studio.Agents[0]}, Workspace: "default",
	})
	if err != nil || !strings.Contains(outcome.Output, "Warranty applies for 30 days.") || !strings.Contains(outcome.Output, "Source: Warranty Policy") {
		t.Fatalf("agent retrieval outcome: %v %#v", err, outcome)
	}
	traces, err := observability.ListRunTrace(ctx, "default", outcome.RunID)
	if err != nil {
		t.Fatal(err)
	}
	return outcome, traces
}

func TestAgentAdvancedRAGShadowAndPrimaryIntegration(t *testing.T) {
	t.Run("shadow", func(t *testing.T) {
		_, shadowTraces := runAgentAdvancedRetrieval(t, map[string]string{
			"CHICHI_ADVANCED_RAG_ENABLED":     "true",
			"CHICHI_ADVANCED_RAG_MODE":        "shadow",
			"CHICHI_UNIFIED_PROVIDER_ENABLED": "true",
			"CHICHI_OPENTELEMETRY_ENABLED":    "true",
		})
		shadowFound := false
		for _, trace := range shadowTraces {
			if trace.Kind == "retrieval" && trace.Name == "rag_advanced_shadow" {
				shadowFound = true
				if trace.Attributes["rollout"] != "shadow" {
					t.Fatalf("shadow trace attributes: %#v", trace.Attributes)
				}
			}
		}
		if !shadowFound {
			t.Fatalf("shadow retrieval comparison trace missing: %#v", shadowTraces)
		}
	})
	t.Run("primary", func(t *testing.T) {
		_, primaryTraces := runAgentAdvancedRetrieval(t, map[string]string{
			"CHICHI_ADVANCED_RAG_ENABLED":     "true",
			"CHICHI_ADVANCED_RAG_MODE":        "primary",
			"CHICHI_UNIFIED_PROVIDER_ENABLED": "true",
			"CHICHI_OPENTELEMETRY_ENABLED":    "true",
		})
		primaryFound := false
		for _, trace := range primaryTraces {
			if trace.Kind == "retrieval" && trace.Name == "rag_advanced_primary" && trace.Attributes["selected"] == "advanced" {
				primaryFound = true
			}
		}
		if !primaryFound {
			t.Fatalf("primary retrieval trace missing selected advanced: %#v", primaryTraces)
		}
	})
}

func TestVisualHashAttachmentAndRolloutIntegration(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"CHICHI_VISUAL_HASH_SEARCH_ENABLED": "true",
		"CHICHI_LOCAL_VECTOR_ENABLED":       "true",
	}))
	ctx := client.Context()
	id := insertOffering(t, ctx, "VIS-INTEGRATION", true)
	img := visualSample(480, 360)
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	raw := encoded.Bytes()
	if err := vector.AttachBytes(ctx, "VIS-INTEGRATION", raw); err != nil {
		t.Fatal(err)
	}
	row, err := db.SelectOne[struct {
		ImageHash        *string `db:"image_hash"`
		ImageSHA256      *string `db:"image_sha256"`
		NormalizedSHA256 *string `db:"normalized_sha256"`
		PHash            *string `db:"phash"`
		DHash            *string `db:"dhash"`
	}](ctx, "select image_hash,image_sha256,normalized_sha256,phash,dhash from chichi_offerings where id=?", id)
	if err != nil {
		t.Fatal(err)
	}
	if row.ImageHash == nil || row.ImageSHA256 == nil || row.NormalizedSHA256 == nil || row.PHash == nil || row.DHash == nil {
		t.Fatalf("visual hashes not persisted: %#v", row)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(ctx, "delete from chichi_offerings where id=?", id)
		if row.ImageHash != nil {
			_ = os.Remove(filepath.Join("storage", "app", "private", "catalog", *row.ImageHash))
		}
	})
	legacy := func(context.Context, string, *gateways.Attachment) ([]vector.Offering, error) {
		return nil, errors.New("legacy vector search disabled")
	}
	rows, visual, selected, err := vector.SearchImageWithRollout(ctx, vector.Config{}, "default", raw, "", legacy, vector.VisualFlags{HashSearchEnabled: true, LocalVector: true})
	if err != nil || len(rows) != 1 || rows[0].ID != id || !visual.ExactResolved || selected != "visual_fallback" {
		t.Fatalf("visual rollout fallback: %v matches=%d exact=%v selected=%s rows=%d", err, len(visual.Matches), visual.ExactResolved, selected, len(rows))
	}
}
