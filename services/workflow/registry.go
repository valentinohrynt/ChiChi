// Package workflow implements versioned, bounded visual AI workflow
// definitions, validation, durable execution and persistence.
package workflow

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

const SchemaVersion = "chichi.workflow/v1"

var (
	slugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
	nodePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,63}$`)
)

type Category string

const (
	CategoryTrigger       Category = "trigger"
	CategoryAI            Category = "ai"
	CategoryLogic         Category = "logic"
	CategoryRetrieval     Category = "retrieval"
	CategoryIntegration   Category = "integration"
	CategoryHuman         Category = "human"
	CategoryCommunication Category = "communication"
)

// NodeSpec is the declarative contract for a visual workflow node type.
type NodeSpec struct {
	Type           string          `json:"type"`
	Category       Category        `json:"category"`
	Title          string          `json:"title"`
	Description    string          `json:"description"`
	Inputs         []string        `json:"inputs"`
	Outputs        []string        `json:"outputs"`
	RequiredConfig []string        `json:"required_config,omitempty"`
	ConfigSchema   json.RawMessage `json:"config_schema,omitempty"`
	SideEffect     bool            `json:"side_effect,omitempty"`
	ReadOnlySafe   bool            `json:"read_only_safe,omitempty"`
}

type NodeRegistry struct {
	specs map[string]NodeSpec
}

func NewNodeRegistry() *NodeRegistry {
	return &NodeRegistry{specs: map[string]NodeSpec{}}
}

func (r *NodeRegistry) Register(spec NodeSpec) error {
	if spec.Type == "" || !slugPattern.MatchString(spec.Type) || spec.Title == "" || spec.Category == "" {
		return errors.New("invalid node specification")
	}
	if len(spec.Inputs) == 0 {
		spec.Inputs = []string{"in"}
	}
	if len(spec.Outputs) == 0 {
		spec.Outputs = []string{"out"}
	}
	if _, exists := r.specs[spec.Type]; exists {
		return errors.New("duplicate node type")
	}
	r.specs[spec.Type] = spec
	return nil
}

func (r *NodeRegistry) Spec(nodeType string) (NodeSpec, bool) {
	if r == nil {
		return NodeSpec{}, false
	}
	spec, ok := r.specs[nodeType]
	return spec, ok
}

func (r *NodeRegistry) List() []NodeSpec {
	out := make([]NodeSpec, 0, len(r.specs))
	for _, spec := range r.specs {
		out = append(out, spec)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Category != out[j].Category {
			return out[i].Category < out[j].Category
		}
		return out[i].Type < out[j].Type
	})
	return out
}

func (r *NodeRegistry) hasPort(nodeType, port string, output bool) bool {
	spec, ok := r.Spec(nodeType)
	if !ok {
		return false
	}
	ports := spec.Inputs
	if output {
		ports = spec.Outputs
	}
	if port == "" {
		return true
	}
	for _, p := range ports {
		if p == port {
			return true
		}
	}
	if output && nodeType == "switch" && (port == "default" || regexp.MustCompile(`^case_[1-5]$`).MatchString(port)) {
		return true
	}
	if output && nodeType == "human_approval" && (port == "approved" || port == "rejected") {
		return true
	}
	return false
}

func builtinSchema(required []string, props map[string]any) json.RawMessage {
	if props == nil {
		props = map[string]any{}
	}
	if required == nil {
		required = []string{}
	}
	raw, _ := json.Marshal(map[string]any{
		"type": "object", "properties": props, "required": required,
	})
	return raw
}

// BuiltinRegistry returns the complete node registry. All node types are
// declarative: definitions cannot inject arbitrary code or SQL.
func BuiltinRegistry() *NodeRegistry {
	r := NewNodeRegistry()
	str := map[string]any{"type": "string"}
	add := func(typ string, cat Category, title, desc string, inputs, outputs []string, req []string, props map[string]any, sideEffect, readOnly bool) {
		if err := r.Register(NodeSpec{
			Type: typ, Category: cat, Title: title, Description: desc,
			Inputs: inputs, Outputs: outputs, RequiredConfig: req,
			ConfigSchema: builtinSchema(req, props), SideEffect: sideEffect, ReadOnlySafe: readOnly,
		}); err != nil {
			panic(err)
		}
	}

	// Trigger nodes.
	for _, t := range []string{"incoming_message", "incoming_image", "incoming_document", "new_customer", "stage_changed", "scheduled_trigger", "webhook_trigger", "manual_trigger", "external_event"} {
		add(t, CategoryTrigger, titleCase(t), "Workflow trigger: "+t, []string{"none"}, []string{"out"}, nil, map[string]any{"source": str, "schedule": str, "event": str}, false, true)
	}

	// AI nodes.
	add("agent", CategoryAI, "Agent", "Run a configured ChiChi agent through Google ADK.", nil, nil, []string{"agent_id"}, map[string]any{"agent_id": str, "prompt": str, "read_only": map[string]any{"type": "boolean"}}, false, false)
	add("llm", CategoryAI, "LLM", "Single model completion.", nil, nil, []string{"prompt"}, map[string]any{"prompt": str, "provider_id": str, "model": str, "response_schema": map[string]any{"type": "object"}}, false, false)
	add("supervisor", CategoryAI, "Supervisor", "Supervisor multi-agent node.", nil, nil, []string{"agents"}, map[string]any{"agents": map[string]any{"type": "array", "items": str}, "prompt": str}, false, false)
	add("specialist_agent", CategoryAI, "Specialist Agent", "Specialist agent delegation.", nil, nil, []string{"agent_id"}, map[string]any{"agent_id": str, "prompt": str}, false, false)
	add("structured_output", CategoryAI, "Structured Output", "Produce schema-validated structured data.", nil, nil, []string{"schema"}, map[string]any{"schema": map[string]any{"type": "object"}, "prompt": str, "provider_id": str}, false, false)
	add("text_transform", CategoryAI, "Text Transform", "Bounded deterministic text transformation.", nil, nil, []string{"template"}, map[string]any{"template": str}, false, true)
	add("classification", CategoryAI, "Classification", "Classify input into configured labels.", nil, nil, []string{"labels"}, map[string]any{"labels": map[string]any{"type": "array", "items": str, "minItems": 1, "maxItems": 50}, "prompt": str, "provider_id": str}, false, false)
	add("summarization", CategoryAI, "Summarization", "Summarize bounded input.", nil, nil, []string{"prompt"}, map[string]any{"prompt": str, "provider_id": str}, false, false)

	// Logic nodes.
	add("condition", CategoryLogic, "Condition", "Evaluate a typed condition.", nil, []string{"true", "false"}, []string{"condition"}, map[string]any{"condition": map[string]any{"type": "object"}}, false, true)
	add("switch", CategoryLogic, "Switch", "Route up to five cases plus default.", nil, []string{"default", "case_1", "case_2", "case_3", "case_4", "case_5"}, []string{"cases"}, map[string]any{"cases": map[string]any{"type": "array", "minItems": 1, "maxItems": 5, "items": map[string]any{"type": "object"}}}, false, true)
	add("loop", CategoryLogic, "Loop", "Bounded loop controller.", nil, []string{"body", "done"}, []string{"max_iterations"}, map[string]any{"max_iterations": map[string]any{"type": "integer", "minimum": 1, "maximum": 100}, "condition": map[string]any{"type": "object"}}, false, true)
	add("parallel", CategoryLogic, "Parallel", "Fan out independent branches with bounded concurrency.", nil, nil, nil, map[string]any{"branches": map[string]any{"type": "array", "items": str}}, false, true)
	add("join", CategoryLogic, "Join", "Wait for all incoming branches and merge results.", nil, nil, nil, map[string]any{"strategy": str}, false, true)
	add("delay", CategoryLogic, "Delay", "Bounded delay.", nil, nil, []string{"ms"}, map[string]any{"ms": map[string]any{"type": "integer", "minimum": 0, "maximum": 30000}}, false, true)
	add("retry", CategoryLogic, "Retry", "Retry policy marker node.", nil, nil, nil, map[string]any{"max_retries": map[string]any{"type": "integer", "minimum": 0, "maximum": 5}}, false, true)
	add("transform", CategoryLogic, "Transform", "Map fields using bounded templates.", nil, nil, []string{"assignments"}, map[string]any{"assignments": map[string]any{"type": "object"}}, false, true)
	add("variable_assignment", CategoryLogic, "Variable Assignment", "Assign workflow variables.", nil, nil, []string{"assignments"}, map[string]any{"assignments": map[string]any{"type": "object"}}, false, true)
	add("end", CategoryLogic, "End", "End a workflow branch.", nil, []string{"none"}, nil, map[string]any{"output": str}, false, true)

	// Retrieval nodes.
	for _, t := range []string{"document_rag", "knowledge_search", "website_search", "product_search", "product_image_search", "hybrid_retrieval", "rerank"} {
		add(t, CategoryRetrieval, titleCase(t), "Retrieval: "+t, nil, nil, []string{"query"}, map[string]any{"query": str, "top_k": map[string]any{"type": "integer", "minimum": 1, "maximum": 50}, "filters": map[string]any{"type": "object"}, "rerank": map[string]any{"type": "boolean"}}, false, true)
	}

	// Integration nodes.
	add("http_request", CategoryIntegration, "HTTP Request", "Approved HTTP request through a configured handler.", nil, nil, []string{"url"}, map[string]any{"url": str, "method": str, "headers": map[string]any{"type": "object"}, "body": map[string]any{"type": "object"}, "tool": str}, true, false)
	add("mcp_tool", CategoryIntegration, "MCP Tool", "Call an approved MCP tool.", nil, nil, []string{"tool"}, map[string]any{"tool": str, "arguments": map[string]any{"type": "object"}}, true, false)
	add("rest_api_tool", CategoryIntegration, "REST API Tool", "Call a configured REST tool.", nil, nil, []string{"tool"}, map[string]any{"tool": str, "arguments": map[string]any{"type": "object"}}, true, false)
	add("database_query", CategoryIntegration, "Database Query", "Execute an approved read-only query template.", nil, nil, []string{"connection_id", "query_template"}, map[string]any{"connection_id": str, "query_template": str, "parameters": map[string]any{"type": "object"}}, false, false)
	add("webhook", CategoryIntegration, "Webhook", "Deliver an outbound webhook.", nil, nil, []string{"url"}, map[string]any{"url": str, "body": map[string]any{"type": "object"}}, true, false)
	add("n8n", CategoryIntegration, "n8n", "Invoke an approved n8n webhook.", nil, nil, []string{"url"}, map[string]any{"url": str, "body": map[string]any{"type": "object"}}, true, false)

	// Human interaction nodes.
	add("human_approval", CategoryHuman, "Human Approval", "Pause durably until an operator approves or rejects.", nil, []string{"approved", "rejected"}, nil, map[string]any{"prompt": str, "expires_in_seconds": map[string]any{"type": "integer", "minimum": 1, "maximum": 604800}}, false, true)
	add("operator_assignment", CategoryHuman, "Operator Assignment", "Assign to a team or operator.", nil, nil, []string{"team"}, map[string]any{"team": str, "assignee": str}, false, false)
	add("customer_confirmation", CategoryHuman, "Customer Confirmation", "Ask the customer to confirm.", nil, []string{"confirmed", "declined"}, []string{"template"}, map[string]any{"template": str}, false, false)
	add("human_handoff", CategoryHuman, "Human Handoff", "Pause and hold for a human agent.", nil, nil, nil, map[string]any{"reason": str}, false, true)
	add("manual_input", CategoryHuman, "Manual Input", "Pause for operator input.", nil, nil, []string{"prompt"}, map[string]any{"prompt": str}, false, true)

	// Communication nodes.
	for _, t := range []string{"send_whatsapp", "send_instagram", "send_telegram", "send_email", "send_live_chat", "send_audio"} {
		add(t, CategoryCommunication, titleCase(t), "Send via "+t, nil, nil, []string{"message"}, map[string]any{"message": str, "target": str, "channel": str}, true, false)
	}

	// Booking provider nodes (provider responses remain authoritative).
	add("booking_query", CategoryIntegration, "Booking Query", "Check availability or retrieve a reservation from a configured booking provider.", nil, nil, []string{"action"},
		map[string]any{
			"action":      map[string]any{"type": "string", "enum": []string{"availability", "get"}},
			"provider_id": str, "service_id": str, "date_from": str, "date_to": str,
			"party_size":     map[string]any{"type": "integer", "minimum": 1, "maximum": 100},
			"reservation_id": str,
		}, false, true)
	add("booking_reservation", CategoryIntegration, "Booking Reservation", "Create, cancel or reschedule a provider-confirmed reservation after explicit approval.", nil, nil, []string{"action"},
		map[string]any{
			"action":      map[string]any{"type": "string", "enum": []string{"create", "cancel", "reschedule"}},
			"provider_id": str, "service_id": str, "slot_start": str, "slot_end": str,
			"party_size": map[string]any{"type": "integer", "minimum": 1, "maximum": 100},
			"scope":      str, "reservation_id": str, "idempotency_key": str,
		}, true, false)
	return r
}

func titleCase(s string) string {
	parts := strings.Split(strings.ReplaceAll(s, "_", " "), " ")
	for i, p := range parts {
		if p != "" {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, " ")
}

// CategoryFor returns the registered category or an empty string.
func (r *NodeRegistry) CategoryFor(nodeType string) Category {
	spec, _ := r.Spec(nodeType)
	return spec.Category
}

func (r *NodeRegistry) String() string {
	return fmt.Sprintf("node registry (%d types)", len(r.specs))
}
