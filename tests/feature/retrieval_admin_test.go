package feature_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"app/services/agent"
	"app/services/knowledge"
	"app/services/observability"
	"app/services/operators"
	"app/tests"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
)

func TestRetrievalAdminWebsiteSourcesBackfillAndRBAC(t *testing.T) {
	disabled := tests.New(t, adminEnv(nil))
	authDisabled := disabled.WithHeader("Authorization", adminBasic("admin", "0123456789abcdef"))
	authDisabled.PostJSON("/admin/retrieval", map[string]any{"action": "backfill"}).AssertStatus(404)
	authDisabled.PostJSON("/admin/retrieval", map[string]any{"action": "website_save", "id": "site"}).AssertStatus(404)
	disabled.Get("/admin/retrieval").AssertStatus(401)

	client := tests.New(t, adminEnv(map[string]string{
		"CHICHI_ADVANCED_RAG_ENABLED":      "true",
		"CHICHI_WEBSITE_KNOWLEDGE_ENABLED": "true",
	}))
	ctx := client.Context()
	auth := client.WithHeader("Authorization", adminBasic("admin", "0123456789abcdef"))

	// Save and update a website source with optimistic concurrency.
	save := map[string]any{
		"action": "website_save", "id": "docs-site", "knowledge_base": "docs",
		"seed_url": "https://example.com/docs", "allowed_hosts": "example.com",
		"allowed_path_prefixes": "/docs", "max_pages": 4, "max_depth": 2,
		"timeout_ms": 8000, "interval_minutes": 0, "max_bytes_per_page": 2097152,
	}
	res := auth.PostJSON("/admin/retrieval", save)
	res.AssertStatus(200)
	var saved struct {
		Source knowledge.WebsiteSource `json:"source"`
	}
	if err := json.Unmarshal([]byte(res.Body), &saved); err != nil || saved.Source.Revision == "" || saved.Source.SeedURL != "https://example.com/docs" {
		t.Fatalf("website save response: %v %s", err, res.Body)
	}
	if sources, err := knowledge.ListWebsiteSources(ctx, "default", 10); err != nil || len(sources) != 1 || sources[0].ID != "docs-site" {
		t.Fatalf("website source persisted: %v %#v", err, sources)
	}
	if other, err := knowledge.ListWebsiteSources(ctx, "other", 10); err != nil || len(other) != 0 {
		t.Fatalf("cross-workspace website source listing: %v %#v", err, other)
	}
	save["revision"], save["max_pages"] = saved.Source.Revision, 6
	res = auth.PostJSON("/admin/retrieval", save)
	res.AssertStatus(200)
	var updated struct {
		Source knowledge.WebsiteSource `json:"source"`
	}
	if err := json.Unmarshal([]byte(res.Body), &updated); err != nil || updated.Source.Revision == saved.Source.Revision || updated.Source.MaxPages != 6 {
		t.Fatalf("website update response: %v %s", err, res.Body)
	}
	stale := map[string]any{}
	for k, v := range save {
		stale[k] = v
	}
	stale["revision"], stale["max_pages"] = saved.Source.Revision, 9
	auth.PostJSON("/admin/retrieval", stale).AssertStatus(422)

	// Unreachable/invalid source sync fails explicitly; delete requires confirmation.
	auth.PostJSON("/admin/retrieval", map[string]any{"action": "website_sync", "id": "missing-site"}).AssertStatus(422)
	auth.PostJSON("/admin/retrieval", map[string]any{"action": "website_delete", "id": "docs-site", "revision": updated.Source.Revision, "confirmation": "yes"}).AssertStatus(422)
	auth.PostJSON("/admin/retrieval", map[string]any{"action": "website_delete", "id": "docs-site", "revision": updated.Source.Revision, "confirmation": "DELETE"}).AssertStatus(200)
	if sources, err := knowledge.ListWebsiteSources(ctx, "default", 10); err != nil || len(sources) != 0 {
		t.Fatalf("website source not deleted: %v %#v", err, sources)
	}

	// Legacy documents mirrored by backfill remain readable in both stores.
	body, err := crypt.EncryptString(ctx, "Refund policy allows 30 days for approved orders.")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if _, err := db.Exec(ctx, "insert into chichi_agent_documents (id,title,ciphertext,chunk_count,created_at,updated_at) values (?,?,?,?,?,?)", "legacy-doc-1", "Refund Policy", body, 1, now, now); err != nil {
		t.Fatal(err)
	}
	res = auth.PostJSON("/admin/retrieval", map[string]any{"action": "backfill", "limit": 8})
	res.AssertStatus(200)
	if !strings.Contains(res.Body, `"backfilled":1`) {
		t.Fatalf("backfill response: %s", res.Body)
	}
	if backed, err := knowledge.HasDocument(ctx, "default", "legacy-doc-1"); err != nil || !backed {
		t.Fatalf("legacy document not mirrored: %v %v", err, backed)
	}
	if docs, err := agent.ListDocuments(ctx); err != nil || len(docs) != 1 || docs[0].ID != "legacy-doc-1" {
		t.Fatalf("legacy document removed by backfill: %v %#v", err, docs)
	}
	// Visual catalog indexing is gated until its flags are enabled.
	auth.PostJSON("/admin/retrieval", map[string]any{"action": "visual_index", "limit": 5}).AssertStatus(404)

	// Catalog operators can manage retrieval sources but other roles cannot.
	if err := operators.Set(ctx, "catalog-user", "catalog", "catalogpass123456", false); err != nil {
		t.Fatal(err)
	}
	catalogAuth := client.WithHeader("Authorization", adminBasic("catalog-user", "catalogpass123456"))
	catalogAuth.PostJSON("/admin/retrieval", map[string]any{
		"action": "website_save", "id": "catalog-site", "seed_url": "https://docs.example.com",
		"allowed_hosts": "docs.example.com", "max_pages": 2, "max_depth": 1, "timeout_ms": 4000,
	}).AssertStatus(200)
	client.WithHeader("Authorization", adminBasic("catalog-user", "wrong-password-123")).PostJSON("/admin/retrieval", map[string]any{"action": "backfill"}).AssertStatus(401)

	audit, err := observability.ListAudit(ctx, observability.AuditFilter{Workspace: "default", Limit: 30})
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, event := range audit {
		found[event.Action] = true
	}
	for _, want := range []string{"knowledge.website.save", "knowledge.website.delete", "knowledge.backfill"} {
		if !found[want] {
			t.Fatalf("missing retrieval audit action %s: %#v", want, found)
		}
	}
}
