package agent

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"app/services/agent/providers"
)

// Probe performs a single tool-calling connectivity check through the shared
// provider adapter. It is not an agent turn and does not touch customer data.
func Probe(ctx context.Context, c Config) error {
	if e := c.Validate(); e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	const message = "Synthetic connectivity check. Call probe once with value chichi-check. No customer data."
	provider, err := providers.NewProvider(providers.Config{
		ID: "legacy-ai", Workspace: "default", Type: providers.Type(c.Provider),
		DisplayName: "Legacy AI", Model: c.Model, APIKey: c.Key, Enabled: true, TimeoutMS: 30000,
	})
	if err != nil {
		return err
	}
	params, _ := json.Marshal(map[string]any{
		"type": "object",
		"properties": map[string]any{
			"value": map[string]any{"type": "string"},
		},
		"required":             []string{"value"},
		"additionalProperties": false,
	})
	resp, err := provider.Complete(ctx, providers.Request{
		Model: c.Model,
		Messages: []providers.Message{
			{Role: "system", Content: "Return the probe tool call only."},
			{Role: "user", Content: message},
		},
		Tools: []providers.ToolDefinition{{
			Name: "probe", Description: "Return the exact string chichi-check.", Parameters: params,
		}},
		ToolChoice: "required",
		MaxTokens:  200,
	})
	if err != nil {
		return err
	}
	if len(resp.ToolCalls) != 1 {
		return errors.New("tool calling not confirmed")
	}
	call := resp.ToolCalls[0]
	if strings.TrimSpace(call.ID) == "" || call.Name != "probe" {
		return errors.New("tool calling not confirmed")
	}
	var a struct {
		Value string `json:"value"`
	}
	if decodeArgs(call.Arguments, &a) != nil || a.Value != "chichi-check" {
		return errors.New("tool calling not confirmed")
	}
	return nil
}
