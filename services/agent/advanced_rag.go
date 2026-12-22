package agent

import (
	"context"
	"errors"
	"strings"
	"time"

	"app/services/knowledge"
	"app/services/observability"
	"app/services/rag"
	"app/services/runtimeoptions"

	"go.laravel.com/db"
)

type retrievalTraceKey struct{}

type retrievalTraceInfo struct {
	TraceID   string
	RunID     string
	Workspace string
}

func withRetrievalTrace(ctx context.Context, traceID, runID, workspace string) context.Context {
	return context.WithValue(ctx, retrievalTraceKey{}, retrievalTraceInfo{TraceID: traceID, RunID: runID, Workspace: workspace})
}

func currentRetrievalTrace(ctx context.Context) (retrievalTraceInfo, bool) {
	info, ok := ctx.Value(retrievalTraceKey{}).(retrievalTraceInfo)
	return info, ok && info.TraceID != "" && info.RunID != ""
}

func advancedRAGEnabled() bool {
	return runtimeoptions.Get("CHICHI_ADVANCED_RAG_ENABLED") == "true"
}

func advancedRAGRollout() string {
	if strings.EqualFold(strings.TrimSpace(runtimeoptions.Get("CHICHI_ADVANCED_RAG_MODE")), "primary") {
		return "primary"
	}
	return "shadow"
}

func ragModeForLegacy(mode string) rag.SearchMode {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "semantic":
		return rag.ModeSemantic
	case "hybrid":
		return rag.ModeHybrid
	default:
		return rag.ModeLexical
	}
}

func advancedRetrieveDocuments(ctx context.Context, rows []documentRow, query, legacyMode string) (knowledge.SearchResult, error) {
	ids := make([]string, 0, len(rows))
	embedder := knowledge.DefaultEmbedder(ctx)
	for _, row := range rows {
		ids = append(ids, row.ID)
		exists, err := knowledge.HasDocument(ctx, "default", row.ID)
		if err != nil {
			return knowledge.SearchResult{}, err
		}
		if exists {
			continue
		}
		body, err := loadDocumentBody(ctx, row)
		if err != nil {
			return knowledge.SearchResult{}, err
		}
		if _, err := knowledge.SyncLegacyDocument(ctx, row.ID, row.Title, body, embedder); err != nil {
			return knowledge.SearchResult{}, err
		}
	}
	if len(ids) == 0 {
		return knowledge.SearchResult{}, errors.New("document scope empty")
	}
	request := knowledge.SearchRequest{
		Workspace: "default", Query: query, Mode: ragModeForLegacy(legacyMode), TopK: 3,
		Filter:   rag.MetadataFilter{Workspace: "default", DocumentIDs: ids, Status: "published"},
		Rerank:   runtimeoptions.Get("CHICHI_RAG_RERANK_ENABLED") == "true",
		Rewrite:  runtimeoptions.Get("CHICHI_RAG_REWRITE_ENABLED") == "true",
		Embedder: embedder,
	}
	if request.Rewrite {
		request.Rewriter = knowledge.NewProviderQueryRewriter(ctx)
	}
	return knowledge.Search(ctx, request)
}

func sourceOverlap(left, right []string) int {
	set := map[string]bool{}
	for _, item := range left {
		set[item] = true
	}
	count := 0
	for _, item := range right {
		if set[item] {
			count++
		}
	}
	return count
}

func recordRetrievalComparison(ctx context.Context, mode, rollout string, legacySources []string, legacyErr error, legacyMS int64, advanced knowledge.SearchResult, advancedErr error, advancedMS int64, selected string) {
	if runtimeoptions.Get("CHICHI_OPENTELEMETRY_ENABLED") != "true" {
		return
	}
	info, ok := currentRetrievalTrace(ctx)
	if !ok {
		traceID, err := observability.NewID()
		if err != nil {
			return
		}
		info = retrievalTraceInfo{TraceID: traceID, RunID: "rag-" + traceID, Workspace: "default"}
	}
	spanID, err := observability.NewID()
	if err != nil {
		return
	}
	now := time.Now().UTC()
	status, errorText := "completed", ""
	if advancedErr != nil {
		status, errorText = "failed", "advanced retrieval failed"
	}
	attributes := map[string]any{
		"rollout": rollout, "mode": mode, "selected": selected,
		"legacy_count": len(legacySources), "advanced_count": len(advanced.Sources),
		"source_overlap":    sourceOverlap(legacySources, advanced.Sources),
		"legacy_latency_ms": legacyMS, "advanced_latency_ms": advancedMS,
		"legacy_error": legacyErr != nil, "rewrite_applied": advanced.Response.RewriteApplied,
		"reranked": advanced.Response.Reranked, "semantic_fallback": advanced.Response.SemanticFallback,
	}
	_ = observability.RecordTrace(ctx, observability.Trace{
		TraceID: info.TraceID, SpanID: spanID, RunID: info.RunID, Workspace: info.Workspace,
		Kind: "retrieval", Name: "rag_advanced_" + rollout, Status: status,
		StartedAt: now.Add(-time.Duration(advancedMS) * time.Millisecond), EndedAt: now,
		DurationMS: advancedMS, Attributes: attributes, Error: errorText,
	})
}

// SearchAdvancedDocuments exposes the advanced persisted index to workflow
// retrieval nodes. When legacy document IDs are supplied they are mirrored
// into the advanced index first without removing legacy data.
func SearchAdvancedDocuments(ctx context.Context, ids []string, request knowledge.SearchRequest) (knowledge.SearchResult, error) {
	if request.Workspace == "" {
		request.Workspace = "default"
	}
	if len(ids) > 8 {
		return knowledge.SearchResult{}, errors.New("too many scoped documents")
	}
	if len(ids) > 0 {
		for _, id := range ids {
			if !studioID.MatchString(id) {
				return knowledge.SearchResult{}, errors.New("invalid document scope")
			}
		}
		if request.Workspace == "default" {
			rows, err := db.Select[documentRow](ctx, "select id,title,ciphertext from chichi_agent_documents where id in (?) order by id limit 8", db.In(ids))
			if err != nil {
				return knowledge.SearchResult{}, err
			}
			for _, row := range rows {
				exists, err := knowledge.HasDocument(ctx, request.Workspace, row.ID)
				if err != nil {
					return knowledge.SearchResult{}, err
				}
				if exists {
					continue
				}
				body, err := loadDocumentBody(ctx, row)
				if err != nil {
					return knowledge.SearchResult{}, err
				}
				if _, err := knowledge.SyncLegacyDocument(ctx, row.ID, row.Title, body, request.Embedder); err != nil {
					return knowledge.SearchResult{}, err
				}
			}
		}
		request.Filter.DocumentIDs = append([]string(nil), ids...)
	}
	return knowledge.Search(ctx, request)
}

// BackfillAdvancedDocuments mirrors legacy documents that are not yet present
// in the advanced index. It stores lexical chunks first; explicit embedding
// indexing remains an operator action.
func BackfillAdvancedDocuments(ctx context.Context, limit int) error {
	if limit <= 0 || limit > 100 {
		limit = 8
	}
	rows, err := db.Select[documentRow](ctx, "select id,title,ciphertext from chichi_agent_documents order by id limit ?", limit)
	if err != nil {
		return err
	}
	for _, row := range rows {
		exists, err := knowledge.HasDocument(ctx, "default", row.ID)
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		body, err := loadDocumentBody(ctx, row)
		if err != nil {
			return err
		}
		if _, err := knowledge.SyncLegacyDocument(ctx, row.ID, row.Title, body, nil); err != nil {
			return err
		}
	}
	return nil
}
