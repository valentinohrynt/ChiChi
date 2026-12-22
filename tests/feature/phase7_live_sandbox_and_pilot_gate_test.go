package feature_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"app/bootstrap"
	"app/services"
	"app/services/agent"
	"app/services/agent/providers"
	"app/services/configcheck"
	"app/services/mcpserver"
	"app/tests"

	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/web"
)

func TestPhase7FailoverCacheRequiresSharedPrimaryStore(t *testing.T) {
	validCases := map[string]map[string]string{
		"default failover order": {
			"CACHE_STORE":           "failover",
			"CACHE_FAILOVER_STORES": "database,memory",
		},
		"implicit failover order": {
			"CACHE_STORE": "failover",
		},
		"shared primary and shared fallback": {
			"CACHE_STORE":           "failover",
			"CACHE_FAILOVER_STORES": "database,redis",
		},
	}
	for name, overrides := range validCases {
		t.Run(name, func(t *testing.T) {
			env := config.NewEnv(p6ProductionEnv(overrides))
			cfg := config.FromEnv(env)
			svc := services.New(env, nil)
			report := configcheck.ValidateConfig(cfg, &svc, true)
			if p6ErrorCode(report, "config.cache.store") {
				t.Fatalf("shared-primary failover rejected: %#v", report.Findings)
			}
		})
	}

	invalidCases := map[string]map[string]string{
		"memory primary with shared fallback": {
			"CACHE_STORE":           "failover",
			"CACHE_FAILOVER_STORES": "memory,database",
		},
		"memory-only failover": {
			"CACHE_STORE":           "failover",
			"CACHE_FAILOVER_STORES": "memory",
		},
	}
	for name, overrides := range invalidCases {
		t.Run(name, func(t *testing.T) {
			env := config.NewEnv(p6ProductionEnv(overrides))
			cfg := config.FromEnv(env)
			svc := services.New(env, nil)
			report := configcheck.ValidateConfig(cfg, &svc, true)
			if !p6ErrorCode(report, "config.cache.store") {
				t.Fatalf("process-local failover primary accepted: %#v", report.Findings)
			}
		})
	}
}

func TestPhase7SearchToolsAreCaseInsensitive(t *testing.T) {
	const origin = "https://p7-search.example"

	t.Run("ADK catalog and knowledge tools with uppercase query", func(t *testing.T) {
		client := tests.New(t, laraveltest.Env(map[string]string{
			"CHICHI_GO_LIVE": "true", "CHICHI_WEB_CHAT_ENABLED": "true", "CHICHI_WEB_CHAT_ORIGINS": origin,
			"CHICHI_UNIFIED_PROVIDER_ENABLED": "true",
		}))
		ctx := client.Context()
		now := time.Now().UTC()
		if _, err := db.Exec(ctx, "insert into chichi_offerings (sku,kind,name,category,description,price_minor,currency,stock,published,created_at,updated_at) values (?,?,?,?,?,?,?,?,?,?,?)",
			"P7-RAIN-1", "product", "P7 Rain Jacket", "outerwear", "Waterproof synthetic jacket", 49900, "IDR", 7, true, now, now); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(ctx, "insert into chichi_knowledge (slug,title,body,published,created_at,updated_at) values (?,?,?,?,?,?)",
			"p7-returns", "P7 Returns Policy", "Synthetic policy: returns are accepted within 14 days with a receipt.", true, now, now); err != nil {
			t.Fatal(err)
		}
		provider := newScriptedProviderServer(t, func(index int, _ providerRequestSnapshot, w http.ResponseWriter) {
			switch index {
			case 0:
				adkToolCallReply(w, "p7-search-catalog", "search_offerings", map[string]any{"query": "RAIN JACKET"}, 7, 2)
			case 1:
				adkToolCallReply(w, "p7-search-catalog-finish", "finish", map[string]any{"ids": []string{"result_1"}}, 9, 3)
			case 2:
				adkToolCallReply(w, "p7-search-knowledge", "get_knowledge", map[string]any{"query": "SYNTHETIC POLICY"}, 7, 2)
			case 3:
				adkToolCallReply(w, "p7-search-knowledge-finish", "finish", map[string]any{"ids": []string{"result_1"}}, 9, 3)
			default:
				http.Error(w, "unexpected provider call", http.StatusTooManyRequests)
			}
		})
		saveProviderFixture(t, ctx, "p7-search-provider", provider.server.URL, "p7-search-secret", "test-model")
		p4SaveRoute(t, ctx, providers.Route{ID: "default", Workspace: "default", Primary: "p7-search-provider", MaxAttempts: 1})
		p5SaveStudio(t, ctx, agent.StudioConfig{Default: "support", Agents: []agent.Profile{{
			ID: "support", Name: "P7 Search Support", ProviderID: "p7-search-provider", Commerce: true, RestrictTools: true,
			Tools: []string{"search_offerings", "get_knowledge"},
		}}})
		token := p5WebchatToken(t, client, origin, "p7-search-visitor")
		_, product := p5WebchatSend(t, client, origin, token, "I need rain gear")
		if !strings.Contains(product, "P7 Rain Jacket") || !strings.Contains(product, "Price: IDR 499.00") || strings.Contains(product, "Unpublished") {
			t.Fatalf("case-insensitive catalog search failed: %q", product)
		}
		_, policy := p5WebchatSend(t, client, origin, token, "Tell me the policy")
		if !strings.Contains(policy, "P7 Returns Policy") || !strings.Contains(policy, "Synthetic policy: returns are accepted") {
			t.Fatalf("case-insensitive knowledge search failed: %q", policy)
		}
	})

	t.Run("MCP catalog and knowledge search with uppercase query", func(t *testing.T) {
		client := tests.New(t, laraveltest.Env(map[string]string{"CHICHI_MCP_SERVER_ENABLED": "true"}))
		ctx := client.Context()
		now := time.Now().UTC()
		if _, err := db.Exec(ctx, "insert into chichi_offerings (sku,kind,name,category,description,price_minor,currency,stock,published,created_at,updated_at) values (?,?,?,?,?,?,?,?,?,?,?)",
			"P7-MCP-1", "product", "P7 MCP Widget", "tools", "Synthetic widget", 1500, "IDR", 9, true, now, now); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(ctx, "insert into chichi_knowledge (slug,title,body,published,created_at,updated_at) values (?,?,?,?,?,?)",
			"p7-mcp-policy", "P7 MCP Policy", "Synthetic policy: MCP search is case insensitive.", true, now, now); err != nil {
			t.Fatal(err)
		}
		rawToken, _, err := mcpserver.CreateToken(ctx, "default", "p7-case-test", []string{"catalog_search", "knowledge_search"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		auth := client.WithHeader("Authorization", "Bearer "+rawToken)
		auth.PostJSON("/api/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{"protocolVersion": "2025-11-25", "clientInfo": map[string]string{"name": "p7-test"}}}).AssertOK()
		auth.PostJSON("/api/mcp", map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"}).AssertStatus(202)
		call := func(id int, name string, args map[string]any) string {
			res := auth.PostJSON("/api/mcp", map[string]any{"jsonrpc": "2.0", "id": id, "method": "tools/call", "params": map[string]any{"name": name, "arguments": args}})
			res.AssertOK()
			var out map[string]any
			if err := json.Unmarshal([]byte(res.Body), &out); err != nil {
				t.Fatalf("MCP response JSON: %v %s", err, res.Body)
			}
			result := out["result"].(map[string]any)
			if result["isError"] != false {
				t.Fatalf("MCP tool error: %#v", out)
			}
			return result["content"].([]any)[0].(map[string]any)["text"].(string)
		}
		if catalog := call(2, "catalog_search", map[string]any{"query": "MCP WIDGET"}); !strings.Contains(catalog, "P7-MCP-1") {
			t.Fatalf("MCP case-insensitive catalog search failed: %s", catalog)
		}
		if knowledge := call(3, "knowledge_search", map[string]any{"query": "MCP SEARCH"}); !strings.Contains(knowledge, "P7 MCP Policy") || !strings.Contains(knowledge, "MCP search is case insensitive") {
			t.Fatalf("MCP case-insensitive knowledge search failed: %s", knowledge)
		}
	})
}

func TestPhase7StandardRouteMiddlewareFailuresAreLogged(t *testing.T) {
	var logs bytes.Buffer
	requestLogger := slog.New(web.LogHandler(slog.NewJSONHandler(&logs, nil))).With("service", "chichi", "environment", "testing")
	previousLogger := slog.Default()
	slog.SetDefault(requestLogger)
	t.Cleanup(func() { slog.SetDefault(previousLogger) })
	options := bootstrap.Options()
	options.Env = config.NewEnv(p6BaseEnv(map[string]string{
		"CHICHI_GO_LIVE": "true", "CHICHI_WEB_CHAT_ENABLED": "true",
		"CHICHI_WEB_CHAT_ORIGINS": "https://p7-log.example",
	}))
	options.Logger = requestLogger
	client := laraveltest.New(t, options, laraveltest.RefreshDatabase)
	originClient := client.WithHeader("Origin", "https://p7-log.example")
	for i := 0; i < 30; i++ {
		originClient.PostJSON("/api/webchat/session", map[string]any{}).AssertOK()
	}
	originClient.PostJSON("/api/webchat/session", map[string]any{}).AssertStatus(429)

	found429 := false
	for _, line := range strings.Split(strings.TrimSpace(logs.String()), "\n") {
		var entry map[string]any
		if json.Unmarshal([]byte(line), &entry) != nil || (entry["msg"] != "http_request" && entry["message"] != "http_request") {
			continue
		}
		if entry["route"] == "/api/webchat/session" && entry["status"] == float64(429) && entry["outcome"] == "client_error" && entry["request_id"] != nil {
			found429 = true
		}
	}
	if !found429 {
		t.Fatalf("429 middleware rejection was not logged as a structured request: %s", logs.String())
	}
}
