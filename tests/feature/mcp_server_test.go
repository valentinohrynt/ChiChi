package feature_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"app/services/mcpserver"
	"app/tests"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
)

func TestMCPServerAuthAllowlistSchemasAndRateLimit(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"CHICHI_MCP_SERVER_ENABLED": "true"}))
	ctx := client.Context()
	now := time.Now().UTC()
	if _, err := db.Exec(ctx, "insert into chichi_offerings (sku,kind,name,category,description,price_minor,currency,stock,published,created_at,updated_at) values (?,?,?,?,?,?,?,?,?,?,?)", "MCP-1", "product", "MCP Widget", "tools", "Read-only catalog item", 1500, "IDR", 9, true, now, now); err != nil {
		t.Fatal(err)
	}
	rawToken, token, err := mcpserver.CreateToken(ctx, "default", "test client", []string{"catalog_search", "workflow_run_status"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	storedHash, err := db.SelectOne[string](ctx, "select token_hash from chichi_mcp_server_tokens where id=?", token.ID)
	if err != nil || storedHash == rawToken || strings.Contains(storedHash, "chichi_mcp_") {
		t.Fatalf("MCP token not stored as hash: %v %q", err, storedHash)
	}
	auth := client.WithHeader("Authorization", "Bearer "+rawToken)
	initRes := auth.PostJSON("/api/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{"protocolVersion": "2025-11-25", "clientInfo": map[string]string{"name": "test"}}})
	initRes.AssertOK()
	if !strings.Contains(initRes.Body, "2025-11-25") || !strings.Contains(initRes.Body, "ChiChi") {
		t.Fatalf("initialize response: %s", initRes.Body)
	}
	auth.PostJSON("/api/mcp", map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"}).AssertStatus(202)
	listRes := auth.PostJSON("/api/mcp", map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list", "params": map[string]any{}})
	listRes.AssertOK()
	if !strings.Contains(listRes.Body, "catalog_search") || strings.Contains(listRes.Body, "knowledge_search") {
		t.Fatalf("tools/list allowlist mismatch: %s", listRes.Body)
	}
	call := func(id int, name string, args map[string]any) map[string]any {
		res := auth.PostJSON("/api/mcp", map[string]any{"jsonrpc": "2.0", "id": id, "method": "tools/call", "params": map[string]any{"name": name, "arguments": args}})
		res.AssertOK()
		var out map[string]any
		if err := json.Unmarshal([]byte(res.Body), &out); err != nil {
			t.Fatalf("response JSON: %v %s", err, res.Body)
		}
		return out
	}
	out := call(3, "catalog_search", map[string]any{"query": "Widget"})
	result := out["result"].(map[string]any)
	if result["isError"] != false || !strings.Contains(result["content"].([]any)[0].(map[string]any)["text"].(string), "MCP-1") {
		t.Fatalf("catalog tool result: %#v", out)
	}
	// Unknown/invalid arguments are validated before the handler runs.
	badArgs := call(4, "catalog_search", map[string]any{"query": "Widget", "extra": true})
	if badArgs["error"] == nil {
		t.Fatalf("invalid arguments accepted: %#v", badArgs)
	}
	// Tools outside the token allowlist are denied.
	denied := call(5, "knowledge_search", map[string]any{"query": "policy"})
	if denied["error"] == nil {
		t.Fatalf("ungranted tool accepted: %#v", denied)
	}
	// Wrong token is unauthorized.
	client.WithHeader("Authorization", "Bearer wrong-token-value-that-is-long-enough-000000").PostJSON("/api/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ping"}).AssertStatus(401)
	// Package-level rate limit is bounded per token.
	server := mcpserver.NewServer("default")
	server.RateLimit = 2
	ping := []byte(`{"jsonrpc":"2.0","id":1,"method":"ping"}`)
	if _, err := server.Handle(ctx, rawToken, ping); err != nil {
		t.Fatal(err)
	}
	if _, err := server.Handle(ctx, rawToken, ping); err != nil {
		t.Fatal(err)
	}
	_, err = server.Handle(ctx, rawToken, ping)
	var rpcErr *mcpserver.RPCError
	if !errors.As(err, &rpcErr) || rpcErr.HTTPStatus != 429 {
		t.Fatalf("rate limit not enforced: %v", err)
	}
	// Revocation immediately denies access; disabling the feature returns 404.
	if err := mcpserver.RevokeToken(ctx, "default", token.ID); err != nil {
		t.Fatal(err)
	}
	auth.PostJSON("/api/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ping"}).AssertStatus(401)
	disabled := tests.New(t)
	disabled.WithHeader("Authorization", "Bearer "+rawToken).PostJSON("/api/mcp", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ping"}).AssertStatus(404)
}
