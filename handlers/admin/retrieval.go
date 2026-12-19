package admin

import (
	"context"
	"strings"
	"time"

	"app/services"
	"app/services/agent"
	"app/services/knowledge"
	"app/services/operators"
	"app/services/runtimeoptions"
	"app/services/vector"

	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

func retrievalRole(r *web.Request) string {
	role := operators.Role(r)
	if role != "admin" && role != "catalog" {
		return ""
	}
	return role
}

// RetrievalIndex surfaces advanced RAG, website knowledge and visual search
// rollout configuration. Legacy document and Qdrant paths remain untouched.
func RetrievalIndex(r *web.Request) *web.Response {
	role := retrievalRole(r)
	if role == "" {
		return web.Abort(403)
	}
	svc := services.From(r)
	features := svc.Features
	sources := []knowledge.WebsiteSource{}
	if features.AdvancedRAGEnabled && features.WebsiteKnowledgeEnabled {
		items, err := knowledge.ListWebsiteSources(r, "default", 100)
		if err != nil {
			return web.Abort(503)
		}
		sources = items
	}
	dimensions := runtimeoptions.Get("CHICHI_EMBEDDING_DIMENSIONS")
	if dimensions == "" {
		dimensions = "1024"
	}
	return inertia.Render("Retrieval", inertia.Props{
		"role":                       role,
		"advanced_rag_enabled":       features.AdvancedRAGEnabled,
		"website_knowledge_enabled":  features.WebsiteKnowledgeEnabled,
		"visual_hash_search_enabled": features.VisualHashSearchEnabled,
		"local_vector_enabled":       features.LocalVectorEnabled,
		"visual_reranking_enabled":   features.VisualRerankingEnabled,
		"unified_provider_enabled":   features.UnifiedProviderEnabled,
		"vector_enabled":             svc.Vector.Enabled,
		"voyage_configured":          strings.TrimSpace(svc.Vector.VoyageKey) != "",
		"qdrant_configured":          svc.Vector.Enabled && strings.TrimSpace(svc.Vector.QdrantURL) != "",
		"embedding_provider_id":      runtimeoptions.Get("CHICHI_EMBEDDING_PROVIDER_ID"),
		"embedding_model":            runtimeoptions.Get("CHICHI_EMBEDDING_MODEL"),
		"embedding_dimensions":       dimensions,
		"embedding_revision":         runtimeoptions.Get("CHICHI_EMBEDDING_REVISION"),
		"rag_mode":                   advancedRAGMode(),
		"rag_rerank":                 runtimeoptions.Get("CHICHI_RAG_RERANK_ENABLED") == "true",
		"rag_rewrite":                runtimeoptions.Get("CHICHI_RAG_REWRITE_ENABLED") == "true",
		"visual_mode":                visualSearchMode(),
		"website_sources":            sources,
	})
}

func advancedRAGMode() string {
	if strings.EqualFold(strings.TrimSpace(runtimeoptions.Get("CHICHI_ADVANCED_RAG_MODE")), "primary") {
		return "primary"
	}
	return "shadow"
}

func visualSearchMode() string {
	if strings.EqualFold(strings.TrimSpace(runtimeoptions.Get("CHICHI_VISUAL_MODE")), "primary") {
		return "primary"
	}
	return "shadow"
}

func splitAllowList(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == '\n' || r == '\r' || r == ','
	})
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// RetrievalAction manages website knowledge sources and triggers bounded
// backfill/index operations. Mutations require explicit feature activation and
// are audit logged.
func RetrievalAction(r *web.Request) *web.Response {
	role := retrievalRole(r)
	if role == "" {
		return web.Abort(403)
	}
	features := services.From(r).Features
	var f struct {
		Action              string `json:"action"`
		ID                  string `json:"id"`
		Revision            string `json:"revision"`
		KnowledgeBase       string `json:"knowledge_base"`
		SeedURL             string `json:"seed_url"`
		AllowedHosts        string `json:"allowed_hosts"`
		AllowedPathPrefixes string `json:"allowed_path_prefixes"`
		MaxPages            int    `json:"max_pages"`
		MaxDepth            int    `json:"max_depth"`
		MaxBytesPerPage     int64  `json:"max_bytes_per_page"`
		TimeoutMS           int    `json:"timeout_ms"`
		IntervalMinutes     int    `json:"interval_minutes"`
		Limit               int    `json:"limit"`
		Confirmation        string `json:"confirmation"`
	}
	if r.BindInto(&f) != nil || len(f.SeedURL) > 2048 || len(f.AllowedHosts) > 4096 || len(f.AllowedPathPrefixes) > 4096 {
		return web.JSON(map[string]string{"error": "Invalid retrieval request."}).WithStatus(422)
	}
	audit := func(action, id string, details map[string]any) *web.Response {
		if err := recordAudit(r, action, "knowledge", id, "success", details); err != nil {
			return web.JSON(map[string]string{"error": "Action completed but audit logging failed."}).WithStatus(503)
		}
		return nil
	}
	switch f.Action {
	case "backfill":
		if !features.AdvancedRAGEnabled {
			return web.JSON(map[string]string{"error": "Advanced RAG is disabled."}).WithStatus(404)
		}
		limit := f.Limit
		if limit <= 0 || limit > 100 {
			limit = 8
		}
		before, _ := knowledge.ListDocuments(r, "default", "", 200)
		if err := agent.BackfillAdvancedDocuments(r, limit); err != nil {
			return web.JSON(map[string]string{"error": err.Error()}).WithStatus(422)
		}
		after, _ := knowledge.ListDocuments(r, "default", "", 200)
		added := len(after) - len(before)
		if added < 0 {
			added = 0
		}
		if failed := audit("knowledge.backfill", "documents", map[string]any{"limit": limit, "added": added}); failed != nil {
			return failed
		}
		return web.JSON(map[string]any{"backfilled": added, "limit": limit})
	case "website_save":
		if !features.AdvancedRAGEnabled || !features.WebsiteKnowledgeEnabled {
			return web.JSON(map[string]string{"error": "Website knowledge is disabled."}).WithStatus(404)
		}
		source, err := knowledge.SaveWebsiteSource(r, knowledge.WebsiteSource{
			ID: f.ID, Workspace: "default", KnowledgeBase: f.KnowledgeBase, SeedURL: f.SeedURL,
			AllowedHosts: splitAllowList(f.AllowedHosts), AllowedPathPrefixes: splitAllowList(f.AllowedPathPrefixes),
			MaxPages: f.MaxPages, MaxDepth: f.MaxDepth, MaxBytesPerPage: f.MaxBytesPerPage,
			TimeoutMS: f.TimeoutMS, IntervalMinutes: f.IntervalMinutes,
		}, f.Revision)
		if err != nil {
			return web.JSON(map[string]string{"error": err.Error()}).WithStatus(422)
		}
		if failed := audit("knowledge.website.save", source.ID, map[string]any{"seed_url": source.SeedURL, "max_pages": source.MaxPages}); failed != nil {
			return failed
		}
		return web.JSON(map[string]any{"source": source})
	case "website_sync":
		if !features.AdvancedRAGEnabled || !features.WebsiteKnowledgeEnabled {
			return web.JSON(map[string]string{"error": "Website knowledge is disabled."}).WithStatus(404)
		}
		if strings.TrimSpace(f.ID) == "" {
			return web.JSON(map[string]string{"error": "Website source ID is required."}).WithStatus(422)
		}
		ctx, cancel := context.WithTimeout(r, 55*time.Second)
		defer cancel()
		result, err := knowledge.SyncWebsiteSource(ctx, "default", f.ID)
		if err != nil {
			return web.JSON(map[string]string{"error": err.Error()}).WithStatus(422)
		}
		if failed := audit("knowledge.website.sync", f.ID, map[string]any{"status": result.Status, "pages": result.Pages, "indexed": result.Indexed}); failed != nil {
			return failed
		}
		return web.JSON(map[string]any{"result": result})
	case "website_delete":
		if !features.AdvancedRAGEnabled || !features.WebsiteKnowledgeEnabled {
			return web.JSON(map[string]string{"error": "Website knowledge is disabled."}).WithStatus(404)
		}
		if f.Confirmation != "DELETE" {
			return web.JSON(map[string]string{"error": "Type DELETE confirmation to remove the source and its indexed pages."}).WithStatus(422)
		}
		if err := knowledge.DeleteWebsiteSource(r, "default", f.ID, f.Revision); err != nil {
			return web.JSON(map[string]string{"error": err.Error()}).WithStatus(422)
		}
		if failed := audit("knowledge.website.delete", f.ID, nil); failed != nil {
			return failed
		}
		return web.JSON(map[string]any{"deleted": true})
	case "visual_index":
		if !features.VisualHashSearchEnabled || (!features.LocalVectorEnabled && !services.From(r).Vector.Enabled) {
			return web.JSON(map[string]string{"error": "Visual catalog indexing is disabled."}).WithStatus(404)
		}
		limit := f.Limit
		if limit <= 0 || limit > 100 {
			limit = 20
		}
		flags := vector.VisualFlagsFromEnv(features.VisualHashSearchEnabled, features.LocalVectorEnabled, features.VisualRerankingEnabled)
		indexed, err := vector.IndexVisualCatalog(r, services.From(r).Vector, "default", limit, flags)
		if err != nil {
			return web.JSON(map[string]string{"error": err.Error()}).WithStatus(422)
		}
		if failed := audit("knowledge.visual_index", "catalog", map[string]any{"indexed": indexed, "limit": limit}); failed != nil {
			return failed
		}
		return web.JSON(map[string]any{"indexed": indexed, "limit": limit})
	default:
		return web.JSON(map[string]string{"error": "Unsupported retrieval action."}).WithStatus(422)
	}
}
