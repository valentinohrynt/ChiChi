package workflow

import (
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
)

type Position struct {
	X int `json:"x"`
	Y int `json:"y"`
}

type Node struct {
	ID       string         `json:"id"`
	Type     string         `json:"type"`
	Name     string         `json:"name,omitempty"`
	Config   map[string]any `json:"config,omitempty"`
	Position Position       `json:"position,omitempty"`
	Disabled bool           `json:"disabled,omitempty"`
}

type Edge struct {
	ID       string `json:"id,omitempty"`
	From     string `json:"from"`
	To       string `json:"to"`
	FromPort string `json:"from_port,omitempty"`
	ToPort   string `json:"to_port,omitempty"`
	Label    string `json:"label,omitempty"`
}

type Trigger struct {
	Type   string         `json:"type"`
	Config map[string]any `json:"config,omitempty"`
}

type Limits struct {
	MaxSteps          int   `json:"max_steps,omitempty"`
	MaxParallel       int   `json:"max_parallel,omitempty"`
	MaxDurationMS     int   `json:"max_duration_ms,omitempty"`
	MaxLoopIterations int   `json:"max_loop_iterations,omitempty"`
	MaxTokens         int64 `json:"max_token_budget,omitempty"`
	MaxCostMicroUSD   int64 `json:"max_cost_microusd,omitempty"`
}

func (l Limits) Normalized() Limits {
	if l.MaxSteps == 0 {
		l.MaxSteps = 100
	}
	if l.MaxParallel == 0 {
		l.MaxParallel = 4
	}
	if l.MaxDurationMS == 0 {
		l.MaxDurationMS = 60000
	}
	if l.MaxLoopIterations == 0 {
		l.MaxLoopIterations = 20
	}
	return l
}

type Permissions struct {
	AllowTools             []string `json:"allow_tools,omitempty"`
	AllowExternalMutations bool     `json:"allow_external_mutations,omitempty"`
	RequireApproval        bool     `json:"require_approval,omitempty"`
	AllowedRoles           []string `json:"allowed_roles,omitempty"`
}

type RetryPolicy struct {
	MaxRetries  int      `json:"max_retries,omitempty"`
	BackoffMS   int      `json:"backoff_ms,omitempty"`
	RetryErrors []string `json:"retry_on,omitempty"`
}

type Definition struct {
	SchemaVersion string         `json:"schema_version"`
	ID            string         `json:"id"`
	Workspace     string         `json:"workspace,omitempty"`
	Name          string         `json:"name"`
	Description   string         `json:"description,omitempty"`
	Version       int            `json:"version,omitempty"`
	Trigger       Trigger        `json:"trigger"`
	Nodes         []Node         `json:"nodes"`
	Edges         []Edge         `json:"edges"`
	Limits        Limits         `json:"limits"`
	Permissions   Permissions    `json:"permissions"`
	RetryPolicy   RetryPolicy    `json:"retry_policy,omitempty"`
	Metadata      map[string]any `json:"metadata,omitempty"`
}

func (d Definition) Clone() Definition {
	raw, _ := json.Marshal(d)
	var out Definition
	_ = json.Unmarshal(raw, &out)
	return out
}

func edgeID(edge Edge) string {
	if edge.ID != "" {
		return edge.ID
	}
	return edge.From + ":" + defaultPort(edge.FromPort, "out") + "->" + edge.To + ":" + defaultPort(edge.ToPort, "in")
}

func defaultPort(port, fallback string) string {
	if port == "" {
		return fallback
	}
	return port
}

var (
	secretKeyPattern = regexp.MustCompile(`(?i)(^|_)(api_?key|access_?token|refresh_?token|client_?secret|secret|password|private_?key|credentials?)$`)
	placeholder      = regexp.MustCompile(`^(\{\{[^}]+\}\}|secret:[a-z0-9_-]+|env:[A-Z0-9_]+)$`)
)

func findLiteralSecret(value any, path string, depth int) error {
	if depth > 12 {
		return errors.New("workflow configuration nesting too deep")
	}
	switch v := value.(type) {
	case map[string]any:
		for key, item := range v {
			if secretKeyPattern.MatchString(key) {
				if text, ok := item.(string); ok && strings.TrimSpace(text) != "" && !placeholder.MatchString(strings.TrimSpace(text)) {
					return errors.New("workflow definition must not contain literal secrets at " + path + "." + key)
				}
			}
			if err := findLiteralSecret(item, path+"."+key, depth+1); err != nil {
				return err
			}
		}
	case []any:
		for i, item := range v {
			if err := findLiteralSecret(item, path+"["+strconv.Itoa(i)+"]", depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

func lookupPath(root any, path string) (any, bool) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, false
	}
	var current any = root
	for _, part := range strings.Split(path, ".") {
		if part == "" {
			return nil, false
		}
		switch node := current.(type) {
		case map[string]any:
			value, ok := node[part]
			if !ok {
				return nil, false
			}
			current = value
		case []any:
			index, err := strconv.Atoi(part)
			if err != nil || index < 0 || index >= len(node) {
				return nil, false
			}
			current = node[index]
		default:
			return nil, false
		}
	}
	return current, true
}

func numberAsFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case float64:
		return n, !math.IsNaN(n) && !math.IsInf(n, 0)
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

// evaluateCondition supports a small typed expression language. It never
// evaluates arbitrary code.
func evaluateCondition(condition map[string]any, root any) (bool, error) {
	return evaluateConditionDepth(condition, root, 0)
}

func evaluateConditionDepth(condition map[string]any, root any, depth int) (bool, error) {
	if depth > 8 {
		return false, errors.New("condition nesting too deep")
	}
	if condition == nil {
		return false, errors.New("condition required")
	}
	if all, ok := condition["all"].([]any); ok {
		if len(all) > 32 {
			return false, errors.New("condition too complex")
		}
		for _, item := range all {
			child, ok := item.(map[string]any)
			if !ok {
				return false, errors.New("invalid all condition")
			}
			pass, err := evaluateConditionDepth(child, root, depth+1)
			if err != nil || !pass {
				return false, err
			}
		}
		return true, nil
	}
	if anyList, ok := condition["any"].([]any); ok {
		if len(anyList) > 32 {
			return false, errors.New("condition too complex")
		}
		for _, item := range anyList {
			child, ok := item.(map[string]any)
			if !ok {
				return false, errors.New("invalid any condition")
			}
			pass, err := evaluateConditionDepth(child, root, depth+1)
			if err != nil {
				return false, err
			}
			if pass {
				return true, nil
			}
		}
		return false, nil
	}
	if not, ok := condition["not"].(map[string]any); ok {
		pass, err := evaluateConditionDepth(not, root, depth+1)
		return !pass, err
	}
	path, ok := condition["path"].(string)
	if !ok || len(path) > 256 {
		return false, errors.New("condition path required")
	}
	actual, exists := lookupPath(root, path)
	operator, _ := condition["operator"].(string)
	if operator == "" {
		operator = "equals"
	}
	expected := condition["value"]
	switch operator {
	case "exists":
		return exists, nil
	case "not_exists":
		return !exists, nil
	case "truthy":
		if !exists {
			return false, nil
		}
		switch v := actual.(type) {
		case bool:
			return v, nil
		case string:
			return strings.TrimSpace(v) != "", nil
		case nil:
			return false, nil
		default:
			f, ok := numberAsFloat(v)
			return !ok || f != 0, nil
		}
	case "equals", "not_equals":
		equal := jsonValueEqual(actual, expected) && exists
		if operator == "not_equals" {
			return !equal, nil
		}
		return equal, nil
	case "greater_than", "gte", "less_than", "lte":
		if !exists {
			return false, nil
		}
		a, ok1 := numberAsFloat(actual)
		b, ok2 := numberAsFloat(expected)
		if !ok1 || !ok2 {
			return false, errors.New("numeric comparison requires numbers")
		}
		switch operator {
		case "greater_than":
			return a > b, nil
		case "gte":
			return a >= b, nil
		case "less_than":
			return a < b, nil
		default:
			return a <= b, nil
		}
	case "contains", "not_contains":
		text, ok1 := actual.(string)
		part, ok2 := expected.(string)
		if !ok1 || !ok2 {
			if list, isList := actual.([]any); isList {
				found := false
				for _, item := range list {
					if jsonValueEqual(item, expected) {
						found = true
						break
					}
				}
				if operator == "not_contains" {
					return !found, nil
				}
				return found, nil
			}
			return false, errors.New("contains requires strings or arrays")
		}
		contained := strings.Contains(text, part)
		if operator == "not_contains" {
			return !contained, nil
		}
		return contained, nil
	case "starts_with", "ends_with":
		text, ok1 := actual.(string)
		part, ok2 := expected.(string)
		if !ok1 || !ok2 {
			return false, errors.New("string operator requires strings")
		}
		if operator == "starts_with" {
			return strings.HasPrefix(text, part), nil
		}
		return strings.HasSuffix(text, part), nil
	case "in", "not_in":
		list, ok := expected.([]any)
		if !ok {
			return false, errors.New("in operator requires array value")
		}
		found := false
		for _, item := range list {
			if jsonValueEqual(actual, item) {
				found = true
				break
			}
		}
		if operator == "not_in" {
			return !found, nil
		}
		return found, nil
	default:
		return false, errors.New("unsupported condition operator")
	}
}

func jsonValueEqual(a, b any) bool {
	if af, ok := numberAsFloat(a); ok {
		if bf, ok := numberAsFloat(b); ok {
			return af == bf
		}
	}
	ar, _ := json.Marshal(a)
	br, _ := json.Marshal(b)
	return string(ar) == string(br)
}

var templatePattern = regexp.MustCompile(`\{\{\s*([A-Za-z0-9_.\[\]-]{1,200})\s*\}\}`)

func renderTemplate(tmpl string, root map[string]any) string {
	return templatePattern.ReplaceAllStringFunc(tmpl, func(match string) string {
		parts := templatePattern.FindStringSubmatch(match)
		if len(parts) != 2 {
			return match
		}
		value, ok := lookupPath(root, parts[1])
		if !ok {
			return ""
		}
		switch v := value.(type) {
		case string:
			return v
		case nil:
			return ""
		default:
			raw, err := json.Marshal(v)
			if err != nil {
				return ""
			}
			return string(raw)
		}
	})
}

func renderValue(value any, root map[string]any) any {
	switch v := value.(type) {
	case string:
		// Preserve non-string values when the template is exactly one placeholder.
		if matches := templatePattern.FindStringSubmatch(strings.TrimSpace(v)); len(matches) == 2 && strings.TrimSpace(v) == matches[0] {
			if out, ok := lookupPath(root, matches[1]); ok {
				return out
			}
			return nil
		}
		return renderTemplate(v, root)
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, item := range v {
			out[k] = renderValue(item, root)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = renderValue(item, root)
		}
		return out
	default:
		return value
	}
}
