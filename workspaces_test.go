package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkspacePaths(t *testing.T) {
	for _, n := range []string{"../escape", "a/b", "UPPER", ""} {
		if _, e := workspacePath("root", n); e == nil {
			t.Fatal(n)
		}
	}
	if _, e := workspacePath("root", "shop-a"); e != nil {
		t.Fatal(e)
	}
	t.Setenv("AI_API_KEY", "private-test")
	t.Setenv("APP_KEY", "private-test")
	t.Setenv("DATABASE_URL", "private-test")
	for _, v := range workspaceEnv("root") {
		if strings.Contains(v, "private-test") {
			t.Fatal("inherited tenant secret")
		}
	}
}

func TestWorkspaceDeploymentIsolationConfiguration(t *testing.T) {
	first, err := renderWorkspaceEnv("shop-a", 8101)
	if err != nil {
		t.Fatal(err)
	}
	second, err := renderWorkspaceEnv("shop-b", 8102)
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{
		"SERVER_PORT=8101", "APP_URL=http://127.0.0.1:8101",
		"CHICHI_DEPLOYMENT_ID=shop-a", "CACHE_PREFIX=chichi_shop-a_cache_",
		"SESSION_COOKIE=chichi_shop-a_session", "QDRANT_COLLECTION=chichi_shop-a",
		"CHICHI_GO_LIVE=false",
	} {
		if !strings.Contains(first, required) {
			t.Fatalf("workspace config missing %q", required)
		}
	}
	for _, flag := range []string{
		"CHICHI_UNIFIED_PROVIDER_ENABLED=false", "CHICHI_MODEL_FALLBACK_ENABLED=false",
		"CHICHI_WORKFLOW_STUDIO_ENABLED=false", "CHICHI_WORKFLOW_DURABLE_ENABLED=false",
		"CHICHI_ADVANCED_RAG_ENABLED=false", "CHICHI_WEBSITE_KNOWLEDGE_ENABLED=false",
		"CHICHI_VISUAL_HASH_SEARCH_ENABLED=false", "CHICHI_LOCAL_VECTOR_ENABLED=false",
		"CHICHI_VISUAL_RERANKING_ENABLED=false", "CHICHI_TELEGRAM_ENABLED=false",
		"CHICHI_WEB_CHAT_ENABLED=false", "CHICHI_EMAIL_ENABLED=false",
		"CHICHI_TTS_ENABLED=false", "CHICHI_ADVANCED_CRM_ENABLED=false",
		"CHICHI_AI_COPILOT_ENABLED=false", "CHICHI_MCP_SERVER_ENABLED=false",
		"CHICHI_PAYMENT_ENABLED=false", "CHICHI_BOOKING_ENABLED=false",
		"CHICHI_EVALUATION_ENABLED=false", "CHICHI_OPENTELEMETRY_ENABLED=false",
	} {
		if !strings.Contains(first, flag) {
			t.Fatalf("workspace config did not preserve default-off flag %q", flag)
		}
	}
	for _, obsolete := range []string{"CHICHI_ADK_ENABLED=", "CHICHI_ADK_DEFAULT_RUNTIME="} {
		if strings.Contains(first, obsolete) {
			t.Fatalf("workspace config still exposes obsolete ADK runtime toggle %q", obsolete)
		}
	}
	adminLine := func(env string) string {
		for _, line := range strings.Split(env, "\n") {
			if strings.HasPrefix(line, "CHICHI_ADMIN_PASSWORD=") {
				return line
			}
		}
		return ""
	}
	if adminLine(first) == "" || adminLine(first) == adminLine(second) {
		t.Fatal("independent workspaces did not receive distinct admin credentials")
	}
	if !strings.Contains(first, "CHICHI_DEPLOYMENT_ID=shop-a") || !strings.Contains(second, "CHICHI_DEPLOYMENT_ID=shop-b") ||
		!strings.Contains(second, "CACHE_PREFIX=chichi_shop-b_cache_") ||
		!strings.Contains(second, "QDRANT_COLLECTION=chichi_shop-b") {
		t.Fatal("deployment namespaces collided across workspaces")
	}
}

func TestWorkspaceRootRejectsParentMigrationConfig(t *testing.T) {
	root := t.TempDir()
	if err := configIsolationCheck(filepath.Join(root, "shop-a")); err != nil {
		t.Fatalf("safe isolated deployment root rejected: %v", err)
	}
	module := filepath.Join(root, "module")
	nested := filepath.Join(module, "deploy", "shop-a")
	if err := os.MkdirAll(nested, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(module, "go.mod"), []byte("module example\n\ngo 1.27\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := configIsolationCheck(nested); err == nil {
		t.Fatal("workspace beneath a Go module accepted; parent .env could leak")
	}
}

func TestWorkspaceEnvDoesNotInheritDeploymentSettings(t *testing.T) {
	for _, key := range []string{"CHICHI_DEPLOYMENT_ID", "CACHE_PREFIX", "SESSION_COOKIE", "QDRANT_COLLECTION", "CHICHI_GATEWAYS_FILE", "VOYAGE_API_KEY"} {
		t.Setenv(key, "parent-deployment-value")
	}
	for _, entry := range workspaceEnv("root") {
		if strings.Contains(entry, "parent-deployment-value") {
			t.Fatalf("workspace child inherited parent deployment setting: %s", entry)
		}
	}
}
