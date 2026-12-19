package workflow

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

func (e *Engine) registerBuiltinHandlers() {
	for _, t := range []string{"incoming_message", "incoming_image", "incoming_document", "new_customer", "stage_changed", "scheduled_trigger", "webhook_trigger", "manual_trigger", "external_event"} {
		typ := t
		e.Handlers[typ] = func(_ context.Context, req HandlerRequest) (HandlerResult, error) {
			return HandlerResult{Output: map[string]any{"trigger": typ, "input": req.Variables}}, nil
		}
	}
	e.Handlers["condition"] = builtinCondition
	e.Handlers["switch"] = builtinSwitch
	e.Handlers["loop"] = builtinLoop
	e.Handlers["delay"] = builtinDelay
	e.Handlers["transform"] = builtinAssignment
	e.Handlers["variable_assignment"] = builtinAssignment
	e.Handlers["text_transform"] = builtinTextTransform
	e.Handlers["parallel"] = builtinPassThrough
	e.Handlers["join"] = builtinJoin
	e.Handlers["retry"] = builtinPassThrough
	e.Handlers["end"] = builtinEnd
	e.Handlers["human_approval"] = builtinApproval
	e.Handlers["manual_input"] = builtinApproval
	e.Handlers["customer_confirmation"] = builtinApproval
	e.Handlers["operator_assignment"] = builtinOperatorAssignment
	e.Handlers["human_handoff"] = builtinHumanHandoff
}

func handlerRoot(req HandlerRequest) map[string]any {
	root := cloneMap(req.Variables)
	root["variables"] = req.Variables
	root["input"] = req.Variables
	root["nodes"] = req.NodeOutputs
	root["upstream"] = req.Input
	return root
}

// Root exposes the typed template/condition root to application handlers.
func (req HandlerRequest) Root() map[string]any { return handlerRoot(req) }

// RenderTemplate renders {{path}} placeholders against a handler root.
func RenderTemplate(tmpl string, root map[string]any) string { return renderTemplate(tmpl, root) }

func builtinCondition(_ context.Context, req HandlerRequest) (HandlerResult, error) {
	condition, _ := req.Node.Config["condition"].(map[string]any)
	pass, err := evaluateCondition(condition, handlerRoot(req))
	if err != nil {
		return HandlerResult{}, &HandlerError{Class: "validation", Message: err.Error()}
	}
	port := "false"
	if pass {
		port = "true"
	}
	return HandlerResult{Output: map[string]any{"result": pass}, Port: port}, nil
}

func builtinSwitch(_ context.Context, req HandlerRequest) (HandlerResult, error) {
	cases, _ := req.Node.Config["cases"].([]any)
	root := handlerRoot(req)
	for i, item := range cases {
		entry, ok := item.(map[string]any)
		if !ok {
			return HandlerResult{}, &HandlerError{Class: "validation", Message: "invalid switch case"}
		}
		condition, _ := entry["condition"].(map[string]any)
		pass, err := evaluateCondition(condition, root)
		if err != nil {
			return HandlerResult{}, &HandlerError{Class: "validation", Message: err.Error()}
		}
		if pass {
			port, _ := entry["port"].(string)
			if port == "" {
				port = fmt.Sprintf("case_%d", i+1)
			}
			return HandlerResult{Output: map[string]any{"matched": port, "index": i}, Port: port}, nil
		}
	}
	return HandlerResult{Output: map[string]any{"matched": "default"}, Port: "default"}, nil
}

func builtinLoop(_ context.Context, req HandlerRequest) (HandlerResult, error) {
	if req.LoopMax <= 0 {
		return HandlerResult{}, &HandlerError{Class: "validation", Message: "loop max_iterations missing"}
	}
	if req.LoopIteration >= req.LoopMax {
		return HandlerResult{Output: map[string]any{"iteration": req.LoopIteration, "done": true}, Port: "done"}, nil
	}
	if condition, ok := req.Node.Config["condition"].(map[string]any); ok && len(condition) > 0 {
		pass, err := evaluateCondition(condition, handlerRoot(req))
		if err != nil {
			return HandlerResult{}, &HandlerError{Class: "validation", Message: err.Error()}
		}
		if !pass {
			return HandlerResult{Output: map[string]any{"iteration": req.LoopIteration, "done": true}, Port: "done"}, nil
		}
	}
	return HandlerResult{Output: map[string]any{"iteration": req.LoopIteration, "done": false}, Port: "body"}, nil
}

func builtinDelay(ctx context.Context, req HandlerRequest) (HandlerResult, error) {
	ms := 0
	if n, ok := numberAsFloat(req.Node.Config["ms"]); ok {
		if n < 0 || n > 30000 {
			return HandlerResult{}, &HandlerError{Class: "validation", Message: "delay out of range"}
		}
		ms = int(n)
	}
	if ms > 0 {
		timer := time.NewTimer(time.Duration(ms) * time.Millisecond)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return HandlerResult{}, &HandlerError{Class: "cancelled", Message: "delay cancelled", Cause: ctx.Err()}
		case <-timer.C:
		}
	}
	return HandlerResult{Output: map[string]any{"delayed_ms": ms}}, nil
}

func builtinAssignment(_ context.Context, req HandlerRequest) (HandlerResult, error) {
	assignments, _ := req.Node.Config["assignments"].(map[string]any)
	if len(assignments) == 0 {
		return HandlerResult{}, &HandlerError{Class: "validation", Message: "assignments required"}
	}
	if len(assignments) > 32 {
		return HandlerResult{}, &HandlerError{Class: "validation", Message: "too many assignments"}
	}
	root := handlerRoot(req)
	values := map[string]any{}
	for key, value := range assignments {
		if !slugPattern.MatchString(strings.ToLower(key)) || strings.Contains(key, "-") {
			return HandlerResult{}, &HandlerError{Class: "validation", Message: "invalid variable name " + key}
		}
		values[key] = renderValue(value, root)
	}
	output := cloneMap(values)
	return HandlerResult{Output: output, Variables: values}, nil
}

func builtinTextTransform(_ context.Context, req HandlerRequest) (HandlerResult, error) {
	tmpl, _ := req.Node.Config["template"].(string)
	if len(tmpl) > 16000 {
		return HandlerResult{}, &HandlerError{Class: "validation", Message: "template too large"}
	}
	text := renderTemplate(tmpl, handlerRoot(req))
	if len(text) > 32000 {
		return HandlerResult{}, &HandlerError{Class: "validation", Message: "transformed text too large"}
	}
	return HandlerResult{Output: map[string]any{"text": text}}, nil
}

func builtinPassThrough(_ context.Context, req HandlerRequest) (HandlerResult, error) {
	return HandlerResult{Output: map[string]any{"upstream": req.Input}}, nil
}

func builtinJoin(_ context.Context, req HandlerRequest) (HandlerResult, error) {
	return HandlerResult{Output: map[string]any{"joined": req.Input, "count": len(req.Input)}}, nil
}

func builtinEnd(_ context.Context, req HandlerRequest) (HandlerResult, error) {
	root := handlerRoot(req)
	output := any(req.Input)
	if tmpl, ok := req.Node.Config["output"].(string); ok && tmpl != "" {
		output = renderValue(tmpl, root)
	}
	return HandlerResult{Output: map[string]any{"output": output}}, nil
}

func builtinApproval(_ context.Context, req HandlerRequest) (HandlerResult, error) {
	prompt := ""
	if tmpl, ok := req.Node.Config["prompt"].(string); ok {
		prompt = renderTemplate(tmpl, handlerRoot(req))
	}
	if tmpl, ok := req.Node.Config["template"].(string); ok && prompt == "" {
		prompt = renderTemplate(tmpl, handlerRoot(req))
	}
	request := map[string]any{"node_id": req.Node.ID, "node_type": req.Node.Type, "prompt": prompt}
	if len(req.Input) > 0 {
		request["upstream"] = sanitizeValue(req.Input)
	}
	return HandlerResult{WaitApproval: true, ApprovalRequest: request}, nil
}

func builtinOperatorAssignment(_ context.Context, req HandlerRequest) (HandlerResult, error) {
	team, _ := req.Node.Config["team"].(string)
	assignee, _ := req.Node.Config["assignee"].(string)
	return HandlerResult{Output: map[string]any{"team": renderTemplate(team, handlerRoot(req)), "assignee": renderTemplate(assignee, handlerRoot(req))}}, nil
}

func builtinHumanHandoff(_ context.Context, req HandlerRequest) (HandlerResult, error) {
	reason, _ := req.Node.Config["reason"].(string)
	return HandlerResult{Output: map[string]any{"handoff": true, "reason": renderTemplate(reason, handlerRoot(req))}}, nil
}

// HandlerErrorFromError converts a plain error into a classified handler error.
func HandlerErrorFromError(err error, retryable bool) error {
	if err == nil {
		return nil
	}
	return &HandlerError{Class: "execution", Message: err.Error(), Retryable: retryable, Cause: err}
}

// ValidateConfigValue validates a node config against its registered schema.
func ValidateConfigValue(registry *NodeRegistry, node Node) error {
	spec, ok := registry.Spec(node.Type)
	if !ok {
		return errors.New("unknown node type")
	}
	return validateNodeConfig(node, spec)
}
