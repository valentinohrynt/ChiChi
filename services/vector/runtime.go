package vector

import (
	"context"
	"errors"
	"fmt"
	"time"

	"app/services/gateways"
	"app/services/observability"
	"app/services/runtimeoptions"

	"go.laravel.com/db"
)

type VisualFlags struct {
	HashSearchEnabled bool
	LocalVector       bool
	RerankEnabled     bool
	Observe           bool
	TraceID           string
	RunID             string
	ParentSpanID      string
}

func VisualFlagsFromEnv(hashSearch, localVector, rerank bool) VisualFlags {
	return VisualFlags{
		HashSearchEnabled: hashSearch, LocalVector: localVector, RerankEnabled: rerank,
		Observe: runtimeoptions.Get("CHICHI_OPENTELEMETRY_ENABLED") == "true",
	}
}

func visualMode() string {
	if runtimeoptions.Get("CHICHI_VISUAL_MODE") == "primary" {
		return "primary"
	}
	return "shadow"
}

// NewConfiguredVisualPipeline builds the opt-in visual pipeline from existing
// Voyage/Qdrant configuration plus optional local vector storage.
func NewConfiguredVisualPipeline(cfg Config, workspace string, flags VisualFlags) *VisualPipeline {
	if workspace == "" {
		workspace = "default"
	}
	pipeline := &VisualPipeline{
		Workspace: workspace, Collection: "chichi_products_visual",
		HashEnabled: flags.HashSearchEnabled, RerankEnabled: flags.RerankEnabled,
		CacheEnabled: flags.HashSearchEnabled,
	}
	if cfg.VoyageKey != "" && cfg.Model != "" {
		pipeline.Embedder = VoyageImageEmbedder{Config: cfg}
	}
	if flags.LocalVector {
		pipeline.VectorStore = NewLocalVectorStore()
	} else if cfg.Enabled {
		pipeline.VectorStore = NewQdrantStore(cfg)
	}
	if pipeline.CacheEnabled {
		pipeline.Cache = NewDBEmbeddingCache()
	}
	return pipeline
}

func (p *VisualPipeline) IndexOffering(ctx context.Context, offering Offering) (bool, error) {
	if p == nil || p.Embedder == nil || p.VectorStore == nil {
		return false, errors.New("visual indexing requires Voyage multimodal configuration and a vector store")
	}
	if offering.ID <= 0 || offering.ImageHash == nil || *offering.ImageHash == "" {
		return false, nil
	}
	attachment, err := imageFile(*offering.ImageHash)
	if err != nil {
		return false, err
	}
	processed, err := PreprocessImage(attachment.Bytes, p.Limits)
	if err != nil {
		return false, err
	}
	space := p.Embedder.Space()
	if err := space.Validate(); err != nil {
		return false, err
	}
	workspace := p.Workspace
	if workspace == "" {
		workspace = "default"
	}
	cacheKey := EmbeddingCacheKey{
		Workspace: workspace, SourceHash: processed.NormalizedSHA256, Provider: space.Provider, Model: space.Model,
		Revision: space.Revision, Dimensions: space.Dimensions, PreprocessVersion: space.PreprocessVersion,
		TaskType: space.TaskType,
	}
	var vector []float32
	if p.CacheEnabled && p.Cache != nil {
		if cached, ok, cacheErr := p.Cache.Get(ctx, cacheKey); cacheErr == nil && ok {
			vector = cached
		}
	}
	if vector == nil {
		vector, err = p.Embedder.EmbedImage(ctx, processed)
		if err != nil {
			return false, err
		}
		if err := validateEmbeddingVector(space, vector); err != nil {
			return false, err
		}
		if p.CacheEnabled && p.Cache != nil {
			_ = p.Cache.Put(ctx, cacheKey, vector)
		}
	}
	collection := p.Collection
	if collection == "" {
		collection = "chichi_products_visual"
	}
	record := VectorRecord{
		ID: fmt.Sprintf("visual-%d", offering.ID), Workspace: workspace, Collection: collection,
		OfferingID: offering.ID, Vector: vector, Space: space, PayloadHash: processed.NormalizedSHA256,
	}
	if err := p.VectorStore.Upsert(ctx, []VectorRecord{record}); err != nil {
		return false, err
	}
	return true, nil
}

// IndexVisualCatalog indexes published catalog images into the configured
// vector store. Unchanged images reuse the encrypted embedding cache.
func IndexVisualCatalog(ctx context.Context, cfg Config, workspace string, limit int, flags VisualFlags) (int, error) {
	if workspace == "" {
		workspace = "default"
	}
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	pipeline := NewConfiguredVisualPipeline(cfg, workspace, flags)
	if pipeline.Embedder == nil || pipeline.VectorStore == nil {
		return 0, errors.New("visual indexing requires Voyage multimodal configuration and a vector store")
	}
	rows, err := db.Select[Offering](ctx, "select "+visualColumns+" from chichi_offerings where published=? and image_hash is not null order by id limit ?", true, limit)
	if err != nil {
		return 0, err
	}
	done := 0
	for _, offering := range rows {
		indexed, err := pipeline.IndexOffering(ctx, offering)
		if err != nil {
			return done, err
		}
		if indexed {
			done++
		}
	}
	return done, nil
}

// SearchImageWithRollout runs the legacy path and optional visual pipeline,
// records a comparison, and selects results according to CHICHI_VISUAL_MODE
// (shadow by default; primary only after explicit rollout).
func SearchImageWithRollout(
	ctx context.Context,
	cfg Config,
	workspace string,
	raw []byte,
	query string,
	legacy func(context.Context, string, *gateways.Attachment) ([]Offering, error),
	flags VisualFlags,
) ([]Offering, VisualSearchResult, string, error) {
	if len(raw) == 0 {
		return nil, VisualSearchResult{}, "legacy", errors.New("image required")
	}
	if workspace == "" {
		workspace = "default"
	}
	mode := visualMode()
	legacyAttachment := &gateways.Attachment{Bytes: raw, Kind: "image"}
	legacyStart := time.Now()
	var legacyRows []Offering
	var legacyErr error
	if legacy != nil {
		legacyRows, legacyErr = legacy(ctx, query, legacyAttachment)
	}
	legacyMS := time.Since(legacyStart).Milliseconds()
	pipeline := NewConfiguredVisualPipeline(cfg, workspace, flags)
	visualStart := time.Now()
	var visual VisualSearchResult
	var visualErr error
	if pipeline.HashEnabled {
		visual, visualErr = pipeline.Search(ctx, raw, VisualSearchOptions{TopK: 5})
	} else {
		visualErr = errors.New("visual hash search disabled")
	}
	visualMS := time.Since(visualStart).Milliseconds()
	selectedRows := legacyRows
	selected := "legacy"
	selectedErr := legacyErr
	if mode == "primary" {
		if visualErr == nil && len(visual.Matches) > 0 {
			selectedRows = visualMatchesToOfferings(visual.Matches)
			selected, selectedErr = "visual", nil
		} else if visualErr == nil && legacyErr != nil {
			selectedRows, selected, selectedErr = []Offering{}, "visual_empty", nil
		}
	} else if legacyErr != nil && visualErr == nil && len(visual.Matches) > 0 {
		selectedRows = visualMatchesToOfferings(visual.Matches)
		selected, selectedErr = "visual_fallback", nil
	}
	recordVisualComparison(ctx, workspace, mode, selected, legacyRows, legacyErr, legacyMS, visual, visualErr, visualMS, flags)
	return selectedRows, visual, selected, selectedErr
}

func visualMatchesToOfferings(matches []VisualMatch) []Offering {
	out := make([]Offering, 0, len(matches))
	seen := map[int64]bool{}
	for _, match := range matches {
		if match.Offering.ID <= 0 || seen[match.Offering.ID] {
			continue
		}
		seen[match.Offering.ID] = true
		out = append(out, match.Offering)
	}
	return out
}

func recordVisualComparison(ctx context.Context, workspace, mode, selected string, legacy []Offering, legacyErr error, legacyMS int64, visual VisualSearchResult, visualErr error, visualMS int64, flags VisualFlags) {
	if !flags.Observe || flags.TraceID == "" {
		return
	}
	spanID, err := observability.NewID()
	if err != nil {
		return
	}
	overlap := 0
	legacyIDs := map[int64]bool{}
	for _, offering := range legacy {
		legacyIDs[offering.ID] = true
	}
	for _, match := range visual.Matches {
		if legacyIDs[match.Offering.ID] {
			overlap++
		}
	}
	status, errorText := "completed", ""
	if visualErr != nil && legacyErr != nil {
		status, errorText = "failed", "both visual and legacy retrieval failed"
	}
	now := time.Now().UTC()
	_ = observability.RecordTrace(ctx, observability.Trace{
		TraceID: flags.TraceID, SpanID: spanID, ParentSpanID: flags.ParentSpanID, RunID: flags.RunID,
		Workspace: workspace, Kind: "retrieval", Name: "visual_search_" + mode, Status: status,
		StartedAt: now.Add(-time.Duration(visualMS) * time.Millisecond), EndedAt: now, DurationMS: visualMS,
		Attributes: map[string]any{
			"rollout": mode, "selected": selected, "legacy_count": len(legacy), "visual_count": len(visual.Matches),
			"overlap": overlap, "legacy_latency_ms": legacyMS, "visual_latency_ms": visualMS,
			"legacy_error": legacyErr != nil, "visual_error": visualErr != nil,
			"exact_resolved": visual.ExactResolved, "embedding_cached": visual.EmbeddingCached,
			"vector_used": visual.VectorUsed, "reranked": visual.Reranked, "warnings": len(visual.Warnings),
		},
		Error: errorText,
	})
}
