// Package mcpserver exposes a read-only, token-scoped subset of ChiChi
// capabilities to external MCP clients. Mutating and administrative tools are
// intentionally not exposed by default.
package mcpserver

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"app/services/agent/structured"
	"app/services/observability"
	"app/services/workflow"

	"go.laravel.com/db"
)

const ServerName = "ChiChi"
const ServerVersion = "1.0"

var (
	idPattern   = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
	toolPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,47}$`)
)

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func randomID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

type Token struct {
	ID         string     `json:"id"`
	Workspace  string     `json:"workspace"`
	Label      string     `json:"label"`
	Tools      []string   `json:"tools"`
	Enabled    bool       `json:"enabled"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

// DefaultReadOnlyTools are the safe tools granted when no explicit allowlist
// is provided.
func DefaultReadOnlyTools() []string {
	return []string{"catalog_search", "knowledge_search", "workflow_run_status"}
}

func validateTools(tools []string) error {
	if len(tools) > 32 {
		return errors.New("too many MCP tools")
	}
	seen := map[string]bool{}
	for _, tool := range tools {
		if !toolPattern.MatchString(tool) || seen[tool] {
			return errors.New("unknown or duplicate MCP tool")
		}
		seen[tool] = true
	}
	return nil
}

// CreateToken returns the raw bearer token once. Only its SHA-256 hash is
// persisted.
func CreateToken(ctx context.Context, workspace, label string, tools []string, expiresAt *time.Time) (string, Token, error) {
	var token Token
	if workspace == "" {
		workspace = "default"
	}
	if len(workspace) > 64 || strings.TrimSpace(label) == "" || len(label) > 100 {
		return "", token, errors.New("invalid MCP token metadata")
	}
	if len(tools) == 0 {
		tools = DefaultReadOnlyTools()
	}
	if err := validateTools(tools); err != nil {
		return "", token, err
	}
	if expiresAt != nil && !expiresAt.After(time.Now().UTC()) {
		return "", token, errors.New("MCP token expiry must be in the future")
	}
	now := time.Now().UTC()
	active, err := db.SelectOne[int64](ctx, "select count(*) from chichi_mcp_server_tokens where workspace=? and enabled=?", workspace, true)
	if err != nil {
		return "", token, err
	}
	if active >= 32 {
		return "", token, errors.New("MCP token limit reached")
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", token, err
	}
	secret := "chichi_mcp_" + base64.RawURLEncoding.EncodeToString(raw)
	id, err := randomID()
	if err != nil {
		return "", token, err
	}
	toolJSON, _ := json.Marshal(tools)
	var expires any
	if expiresAt != nil {
		expires = *expiresAt
	}
	_, err = db.Exec(ctx, "insert into chichi_mcp_server_tokens (id,workspace,label,token_hash,tools,enabled,expires_at,created_at,updated_at) values (?,?,?,?,?,?,?,?,?)",
		id, workspace, strings.TrimSpace(label), hashToken(secret), string(toolJSON), true, expires, now, now)
	if err != nil {
		return "", token, err
	}
	token = Token{ID: id, Workspace: workspace, Label: label, Tools: tools, Enabled: true, ExpiresAt: expiresAt, CreatedAt: now}
	return secret, token, nil
}

type tokenRow struct {
	ID         string     `db:"id"`
	Workspace  string     `db:"workspace"`
	Label      string     `db:"label"`
	TokenHash  string     `db:"token_hash"`
	Tools      string     `db:"tools"`
	Enabled    bool       `db:"enabled"`
	ExpiresAt  *time.Time `db:"expires_at"`
	LastUsedAt *time.Time `db:"last_used_at"`
	CreatedAt  time.Time  `db:"created_at"`
}

func decodeToken(row tokenRow) (Token, error) {
	var tools []string
	if err := json.Unmarshal([]byte(row.Tools), &tools); err != nil {
		return Token{}, errors.New("MCP token tool list corrupt")
	}
	return Token{ID: row.ID, Workspace: row.Workspace, Label: row.Label, Tools: tools, Enabled: row.Enabled, ExpiresAt: row.ExpiresAt, LastUsedAt: row.LastUsedAt, CreatedAt: row.CreatedAt}, nil
}

func ListTokens(ctx context.Context, workspace string) ([]Token, error) {
	if workspace == "" {
		workspace = "default"
	}
	rows, err := db.Select[tokenRow](ctx, "select id,workspace,label,token_hash,tools,enabled,expires_at,last_used_at,created_at from chichi_mcp_server_tokens where workspace=? order by created_at desc limit 100", workspace)
	if err != nil {
		return nil, err
	}
	out := make([]Token, 0, len(rows))
	for _, row := range rows {
		token, err := decodeToken(row)
		if err != nil {
			return nil, err
		}
		out = append(out, token)
	}
	return out, nil
}

func RevokeToken(ctx context.Context, workspace, id string) error {
	if workspace == "" || id == "" {
		return errors.New("invalid token revocation")
	}
	res, err := db.Exec(ctx, "update chichi_mcp_server_tokens set enabled=?,updated_at=? where workspace=? and id=? and enabled=?", false, time.Now().UTC(), workspace, id, true)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil || n != 1 {
		return errors.New("MCP token not found")
	}
	return nil
}

func authenticate(ctx context.Context, workspace, raw string) (Token, error) {
	if len(raw) < 40 || len(raw) > 128 || strings.ContainsAny(raw, " \t\r\n") {
		return Token{}, errors.New("invalid MCP token")
	}
	row, err := db.SelectOne[tokenRow](ctx, "select id,workspace,label,token_hash,tools,enabled,expires_at,last_used_at,created_at from chichi_mcp_server_tokens where workspace=? and token_hash=?", workspace, hashToken(raw))
	if err != nil {
		return Token{}, errors.New("invalid MCP token")
	}
	token, err := decodeToken(row)
	if err != nil || !token.Enabled || token.ExpiresAt != nil && !time.Now().UTC().Before(*token.ExpiresAt) {
		return Token{}, errors.New("MCP token disabled or expired")
	}
	now := time.Now().UTC()
	_, _ = db.Exec(ctx, "update chichi_mcp_server_tokens set last_used_at=?,updated_at=? where id=?", now, now, token.ID)
	token.LastUsedAt = &now
	return token, nil
}

type Tool struct {
	Name        string
	Description string
	InputSchema json.RawMessage
	ReadOnly    bool
	Handler     func(ctx context.Context, workspace string, args json.RawMessage) (any, error)
}

type Server struct {
	Workspace  string
	Tools      map[string]Tool
	RateLimit  int
	rateMu     sync.Mutex
	rateWindow map[string][]time.Time
}

func NewServer(workspace string) *Server {
	if workspace == "" {
		workspace = "default"
	}
	s := &Server{Workspace: workspace, Tools: map[string]Tool{}, RateLimit: 60, rateWindow: map[string][]time.Time{}}
	s.registerBuiltins()
	return s
}

func (s *Server) Register(tool Tool) error {
	if !toolPattern.MatchString(tool.Name) || strings.TrimSpace(tool.Description) == "" || len(tool.Description) > 700 || tool.Handler == nil || !tool.ReadOnly {
		return errors.New("MCP server only accepts safe read-only tools")
	}
	if _, err := structured.Parse(tool.InputSchema); err != nil {
		return errors.New("invalid MCP tool schema")
	}
	if _, exists := s.Tools[tool.Name]; exists {
		return errors.New("duplicate MCP tool")
	}
	s.Tools[tool.Name] = tool
	return nil
}

func (s *Server) registerBuiltins() {
	catalogSchema := json.RawMessage(`{"type":"object","properties":{"query":{"type":"string","maxLength":200},"category":{"type":"string","maxLength":100},"limit":{"type":"integer","minimum":1,"maximum":20}},"required":["query"],"additionalProperties":false}`)
	_ = s.Register(Tool{
		Name: "catalog_search", Description: "Search published catalog products and services (read-only).", InputSchema: catalogSchema, ReadOnly: true,
		Handler: func(ctx context.Context, workspace string, args json.RawMessage) (any, error) {
			var input struct {
				Query    string `json:"query"`
				Category string `json:"category"`
				Limit    int    `json:"limit"`
			}
			if err := json.Unmarshal(args, &input); err != nil {
				return nil, errors.New("invalid arguments")
			}
			if input.Limit == 0 {
				input.Limit = 5
			}
			rows, err := db.Select[struct {
				SKU         string `db:"sku" json:"sku"`
				Kind        string `db:"kind" json:"kind"`
				Name        string `db:"name" json:"name"`
				Category    string `db:"category" json:"category"`
				Description string `db:"description" json:"description"`
				PriceMinor  *int64 `db:"price_minor" json:"price_minor"`
				Currency    string `db:"currency" json:"currency"`
				Stock       *int64 `db:"stock" json:"stock"`
			}](ctx, "select sku,kind,name,category,description,price_minor,currency,stock from chichi_offerings where published=? and (lower(name) like ? or lower(category) like ? or lower(sku) like ? or lower(description) like ?) and (?='' or category=?) order by name,sku limit ?", true,
				"%"+strings.ToLower(strings.TrimSpace(input.Query))+"%", "%"+strings.ToLower(strings.TrimSpace(input.Query))+"%", "%"+strings.ToLower(strings.TrimSpace(input.Query))+"%", "%"+strings.ToLower(strings.TrimSpace(input.Query))+"%", input.Category, input.Category, input.Limit)
			if err != nil {
				return nil, errors.New("catalog unavailable")
			}
			return rows, nil
		},
	})
	knowledgeSchema := json.RawMessage(`{"type":"object","properties":{"query":{"type":"string","minLength":1,"maxLength":200},"limit":{"type":"integer","minimum":1,"maximum":10}},"required":["query"],"additionalProperties":false}`)
	_ = s.Register(Tool{
		Name: "knowledge_search", Description: "Search published business knowledge entries (read-only).", InputSchema: knowledgeSchema, ReadOnly: true,
		Handler: func(ctx context.Context, workspace string, args json.RawMessage) (any, error) {
			var input struct {
				Query string `json:"query"`
				Limit int    `json:"limit"`
			}
			if err := json.Unmarshal(args, &input); err != nil {
				return nil, errors.New("invalid arguments")
			}
			if input.Limit == 0 {
				input.Limit = 3
			}
			rows, err := db.Select[struct {
				Slug  string `db:"slug" json:"slug"`
				Title string `db:"title" json:"title"`
				Body  string `db:"body" json:"body"`
			}](ctx, "select slug,title,body from chichi_knowledge where published=? and (lower(title) like ? or lower(body) like ?) order by title limit ?", true, "%"+strings.ToLower(strings.TrimSpace(input.Query))+"%", "%"+strings.ToLower(strings.TrimSpace(input.Query))+"%", input.Limit)
			if err != nil {
				return nil, errors.New("knowledge unavailable")
			}
			return rows, nil
		},
	})
	workflowSchema := json.RawMessage(`{"type":"object","properties":{"run_id":{"type":"string","minLength":1,"maxLength":128}},"required":["run_id"],"additionalProperties":false}`)
	_ = s.Register(Tool{
		Name: "workflow_run_status", Description: "Read status of a workflow run in the token workspace (read-only).", InputSchema: workflowSchema, ReadOnly: true,
		Handler: func(ctx context.Context, workspace string, args json.RawMessage) (any, error) {
			var input struct {
				RunID string `json:"run_id"`
			}
			if err := json.Unmarshal(args, &input); err != nil {
				return nil, errors.New("invalid arguments")
			}
			run, err := workflow.NewDBStore().GetRun(ctx, input.RunID)
			if err != nil || run.Workspace != "" && run.Workspace != workspace {
				return nil, errors.New("workflow run not found")
			}
			return map[string]any{"run_id": run.ID, "workflow_id": run.WorkflowID, "workflow_version": run.WorkflowVersion, "status": run.Status, "waiting_node": run.WaitingNode, "approval_id": run.ApprovalID, "updated_at": run.UpdatedAt}, nil
		},
	})
}

type jsonRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type jsonRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type jsonRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *jsonRPCError   `json:"error,omitempty"`
}

type RPCError struct {
	Code       int
	Message    string
	HTTPStatus int
}

func (e *RPCError) Error() string { return e.Message }

func (s *Server) allowRequest(tokenID string, now time.Time) bool {
	limit := s.RateLimit
	if limit <= 0 {
		limit = 60
	}
	s.rateMu.Lock()
	defer s.rateMu.Unlock()
	window := s.rateWindow[tokenID]
	kept := window[:0]
	for _, at := range window {
		if now.Sub(at) < time.Minute {
			kept = append(kept, at)
		}
	}
	if len(kept) >= limit {
		s.rateWindow[tokenID] = kept
		return false
	}
	s.rateWindow[tokenID] = append(kept, now)
	return true
}

func rpcError(id json.RawMessage, code int, message string) []byte {
	response := jsonRPCResponse{JSONRPC: "2.0", ID: id, Error: &jsonRPCError{Code: code, Message: message}}
	raw, _ := json.Marshal(response)
	return raw
}

// Handle processes one JSON-RPC request for a workspace bearer token. A nil
// response with nil error represents a notification (e.g. initialized).
func (s *Server) Handle(ctx context.Context, rawToken string, body []byte) ([]byte, error) {
	if s == nil {
		return nil, &RPCError{Code: -32603, Message: "server unavailable", HTTPStatus: 500}
	}
	if len(body) == 0 || len(body) > 128*1024 {
		return rpcError(nil, -32600, "invalid request"), nil
	}
	token, err := authenticate(ctx, s.Workspace, rawToken)
	if err != nil {
		return nil, &RPCError{Code: -32001, Message: "unauthorized", HTTPStatus: 401}
	}
	if !s.allowRequest(token.ID, time.Now().UTC()) {
		s.recordAudit(ctx, token, "rate_limit", "rate_limited")
		return nil, &RPCError{Code: -32002, Message: "rate limit exceeded", HTTPStatus: 429}
	}
	var request jsonRPCRequest
	if err := json.Unmarshal(body, &request); err != nil || request.JSONRPC != "2.0" || request.Method == "" {
		return rpcError(request.ID, -32600, "invalid request"), nil
	}
	isNotification := len(request.ID) == 0
	var result any
	var rpcErr *jsonRPCError
	switch request.Method {
	case "notifications/initialized":
		return nil, nil
	case "initialize":
		var params struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(request.Params, &params)
		version := "2026-07-28"
		if params.ProtocolVersion == "2025-11-25" || params.ProtocolVersion == "2026-07-28" {
			version = params.ProtocolVersion
		}
		result = map[string]any{
			"protocolVersion": version,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": ServerName, "version": ServerVersion},
		}
	case "ping":
		result = map[string]any{}
	case "tools/list":
		tools := []map[string]any{}
		for _, name := range token.Tools {
			if tool, ok := s.Tools[name]; ok && tool.ReadOnly {
				tools = append(tools, map[string]any{"name": tool.Name, "description": tool.Description, "inputSchema": tool.InputSchema})
			}
		}
		sort.Slice(tools, func(i, j int) bool { return tools[i]["name"].(string) < tools[j]["name"].(string) })
		result = map[string]any{"tools": tools}
	case "tools/call":
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if json.Unmarshal(request.Params, &params) != nil || !toolPattern.MatchString(params.Name) {
			rpcErr = &jsonRPCError{Code: -32602, Message: "invalid tool call"}
			break
		}
		allowed := false
		for _, name := range token.Tools {
			if name == params.Name {
				allowed = true
				break
			}
		}
		tool, exists := s.Tools[params.Name]
		if !allowed || !exists {
			s.recordAudit(ctx, token, params.Name, "denied")
			rpcErr = &jsonRPCError{Code: -32001, Message: "tool not allowed"}
			break
		}
		if !tool.ReadOnly {
			rpcErr = &jsonRPCError{Code: -32001, Message: "mutating tools are disabled"}
			break
		}
		schema, err := structured.Parse(tool.InputSchema)
		if err != nil {
			rpcErr = &jsonRPCError{Code: -32603, Message: "tool schema unavailable"}
			break
		}
		if params.Arguments == nil {
			params.Arguments = json.RawMessage("{}")
		}
		if _, err := schema.Validate(params.Arguments); err != nil {
			s.recordAudit(ctx, token, params.Name, "failure")
			rpcErr = &jsonRPCError{Code: -32602, Message: "invalid tool arguments"}
			break
		}
		toolCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		output, callErr := tool.Handler(toolCtx, token.Workspace, params.Arguments)
		cancel()
		if callErr != nil {
			s.recordAudit(ctx, token, params.Name, "failure")
			result = map[string]any{"content": []any{map[string]any{"type": "text", "text": callErr.Error()}}, "isError": true}
			break
		}
		encoded, err := json.Marshal(output)
		if err != nil || len(encoded) > 256*1024 {
			rpcErr = &jsonRPCError{Code: -32603, Message: "tool result too large"}
			break
		}
		s.recordAudit(ctx, token, params.Name, "success")
		result = map[string]any{"content": []any{map[string]any{"type": "text", "text": string(encoded)}}, "isError": false}
	default:
		rpcErr = &jsonRPCError{Code: -32601, Message: "method not found"}
	}
	if isNotification {
		return nil, nil
	}
	if rpcErr != nil {
		s.recordAudit(ctx, token, request.Method, "failure")
		return rpcError(request.ID, rpcErr.Code, rpcErr.Message), nil
	}
	response := jsonRPCResponse{JSONRPC: "2.0", ID: request.ID, Result: result}
	raw, err := json.Marshal(response)
	if err != nil {
		return rpcError(request.ID, -32603, "internal error"), nil
	}
	return raw, nil
}

func (s *Server) recordAudit(ctx context.Context, token Token, tool, outcome string) {
	_ = observability.RecordAudit(ctx, observability.AuditEvent{
		Workspace: token.Workspace, Actor: "mcp:" + token.ID, Action: "mcp.tool_call", ResourceType: "mcp_tool",
		ResourceID: tool, Outcome: mapOutcome(outcome), Details: map[string]any{"tool": tool, "result": outcome},
	})
}

func mapOutcome(value string) string {
	switch value {
	case "success":
		return "success"
	case "denied", "rate_limited":
		return "denied"
	default:
		return "failure"
	}
}
