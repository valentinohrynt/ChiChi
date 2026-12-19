package mcp

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"app/services"
	"app/services/mcpserver"
)

var defaultServer = mcpserver.NewServer("default")

func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": nil, "error": map[string]any{"code": -32001, "message": message}})
}

// Endpoint exposes the token-scoped, read-only MCP server over HTTP JSON-RPC.
func Endpoint(w http.ResponseWriter, r *http.Request) {
	svc := services.From(r.Context())
	if !svc.Features.MCPServerEnabled {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	token := ""
	if header := r.Header.Get("Authorization"); strings.HasPrefix(header, "Bearer ") {
		token = strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	}
	if token == "" {
		token = strings.TrimSpace(r.Header.Get("X-ChiChi-MCP-Token"))
	}
	if token == "" {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 128*1024+1))
	if err != nil || len(body) > 128*1024 {
		writeError(w, http.StatusRequestEntityTooLarge, "request too large")
		return
	}
	response, err := defaultServer.Handle(r.Context(), token, body)
	if err != nil {
		var rpc *mcpserver.RPCError
		if errors.As(err, &rpc) {
			status := rpc.HTTPStatus
			if status == 0 {
				status = http.StatusBadRequest
			}
			writeError(w, status, rpc.Message)
			return
		}
		writeError(w, http.StatusInternalServerError, "server error")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if response == nil {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(response)
}
