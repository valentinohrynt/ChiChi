package workflow

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"app/services/agent/structured"
)

type compiled struct {
	def         Definition
	registry    *NodeRegistry
	byID        map[string]Node
	order       map[string]int
	out         map[string][]Edge
	in          map[string][]Edge
	triggerID   string
	loopCycles  map[string]map[string]bool
	cycleIn     map[string]map[string]bool
	limits      Limits
	edgeIDByKey map[string]string
}

func ValidateDefinition(def Definition, registry *NodeRegistry) error {
	_, err := Compile(def, registry)
	return err
}

func Compile(def Definition, registry *NodeRegistry) (*compiled, error) {
	if registry == nil {
		return nil, errors.New("node registry required")
	}
	if def.SchemaVersion != SchemaVersion {
		return nil, fmt.Errorf("unsupported workflow schema version %q", def.SchemaVersion)
	}
	if !slugPattern.MatchString(def.ID) || len(strings.TrimSpace(def.Name)) == 0 || len(def.Name) > 120 || len(def.Description) > 2000 || def.Version < 0 {
		return nil, errors.New("invalid workflow identity or metadata")
	}
	if def.Workspace != "" && len(def.Workspace) > 64 {
		return nil, errors.New("invalid workflow workspace")
	}
	if len(def.Nodes) == 0 || len(def.Nodes) > 128 || len(def.Edges) > 512 {
		return nil, errors.New("workflow node or edge limit exceeded")
	}
	if err := findLiteralSecret(map[string]any{"trigger": def.Trigger.Config, "nodes": nodesAsAny(def.Nodes), "metadata": def.Metadata}, "workflow", 0); err != nil {
		return nil, err
	}
	limits := def.Limits.Normalized()
	if limits.MaxSteps < 1 || limits.MaxSteps > 1000 || limits.MaxParallel < 1 || limits.MaxParallel > 16 ||
		limits.MaxDurationMS < 100 || limits.MaxDurationMS > 300000 || limits.MaxLoopIterations < 1 || limits.MaxLoopIterations > 100 ||
		limits.MaxTokens < 0 || limits.MaxTokens > 10_000_000 || limits.MaxCostMicroUSD < 0 || limits.MaxCostMicroUSD > 1_000_000_000_000 {
		return nil, errors.New("workflow limits out of range")
	}
	if def.RetryPolicy.MaxRetries < 0 || def.RetryPolicy.MaxRetries > 5 || def.RetryPolicy.BackoffMS < 0 || def.RetryPolicy.BackoffMS > 30000 || len(def.RetryPolicy.RetryErrors) > 8 {
		return nil, errors.New("invalid workflow retry policy")
	}
	for _, role := range def.Permissions.AllowedRoles {
		if !regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`).MatchString(role) {
			return nil, errors.New("invalid permission role")
		}
	}
	if len(def.Permissions.AllowTools) > 32 {
		return nil, errors.New("too many allowed workflow tools")
	}
	switch def.Trigger.Type {
	case "incoming_message", "incoming_image", "incoming_document", "new_customer", "stage_changed", "scheduled_trigger", "webhook_trigger", "manual_trigger", "external_event":
	default:
		return nil, errors.New("invalid workflow trigger type")
	}

	c := &compiled{
		def: def, registry: registry, byID: map[string]Node{}, order: map[string]int{},
		out: map[string][]Edge{}, in: map[string][]Edge{}, loopCycles: map[string]map[string]bool{},
		cycleIn: map[string]map[string]bool{}, limits: limits, edgeIDByKey: map[string]string{},
	}
	triggerCount := 0
	hasApproval := false
	hasSideEffect := false
	allowedTools := map[string]bool{}
	for _, tool := range def.Permissions.AllowTools {
		if !regexp.MustCompile(`^[a-z][a-z0-9_]{0,47}$`).MatchString(tool) {
			return nil, errors.New("invalid allowed tool ID")
		}
		allowedTools[tool] = true
	}
	for i, node := range def.Nodes {
		if !nodePattern.MatchString(node.ID) || len(node.Name) > 120 || node.Position.X < 0 || node.Position.X > 10000 || node.Position.Y < 0 || node.Position.Y > 10000 {
			return nil, fmt.Errorf("invalid node %q", node.ID)
		}
		if _, exists := c.byID[node.ID]; exists {
			return nil, fmt.Errorf("duplicate node ID %q", node.ID)
		}
		spec, ok := registry.Spec(node.Type)
		if !ok {
			return nil, fmt.Errorf("unknown node type %q", node.Type)
		}
		c.byID[node.ID] = node
		c.order[node.ID] = i
		if !node.Disabled {
			if err := validateNodeConfig(node, spec); err != nil {
				return nil, fmt.Errorf("node %s: %w", node.ID, err)
			}
			if spec.Category == CategoryTrigger {
				triggerCount++
				if node.Type != def.Trigger.Type {
					return nil, errors.New("trigger node type must match workflow trigger")
				}
				c.triggerID = node.ID
			}
			if node.Type == "human_approval" {
				hasApproval = true
			}
			if spec.SideEffect {
				hasSideEffect = true
				if !def.Permissions.AllowExternalMutations {
					return nil, fmt.Errorf("node %s requires external mutation permission", node.ID)
				}
			}
			if spec.Category == CategoryIntegration || spec.Category == CategoryAI {
				for _, key := range []string{"tool", "tool_id"} {
					if value, ok := node.Config[key].(string); ok && value != "" {
						if !allowedTools[value] {
							return nil, fmt.Errorf("node %s references ungranted tool %q", node.ID, value)
						}
					}
				}
			}
			if node.Type == "loop" {
				iterations, _ := numberAsFloat(node.Config["max_iterations"])
				if int(iterations) < 1 || int(iterations) > limits.MaxLoopIterations {
					return nil, fmt.Errorf("loop %s exceeds workflow max_loop_iterations", node.ID)
				}
				if condition, ok := node.Config["condition"].(map[string]any); ok {
					if _, err := evaluateCondition(condition, map[string]any{}); err != nil && !isMissingPathError(err) {
						if _, validationErr := validateConditionStructure(condition); validationErr != nil {
							return nil, fmt.Errorf("loop %s: %w", node.ID, validationErr)
						}
					}
				}
			}
			if node.Type == "condition" {
				condition, _ := node.Config["condition"].(map[string]any)
				if _, err := validateConditionStructure(condition); err != nil {
					return nil, fmt.Errorf("node %s: %w", node.ID, err)
				}
			}
		}
	}
	if triggerCount != 1 || c.triggerID == "" {
		return nil, errors.New("workflow requires exactly one enabled trigger node matching trigger.type")
	}
	if hasSideEffect && def.Permissions.RequireApproval && !hasApproval {
		return nil, errors.New("external mutation workflows require a human_approval node")
	}

	seenEdge := map[string]bool{}
	outPortCount := map[string]int{}
	for i := range def.Edges {
		edge := def.Edges[i]
		if edge.From == "" || edge.To == "" || len(edge.Label) > 120 {
			return nil, errors.New("invalid edge")
		}
		from, okFrom := c.byID[edge.From]
		to, okTo := c.byID[edge.To]
		if !okFrom || !okTo {
			return nil, errors.New("edge references missing node")
		}
		if edge.From == edge.To {
			return nil, errors.New("self-loop edges are not allowed; use a loop node")
		}
		edge.FromPort = defaultPort(edge.FromPort, "out")
		edge.ToPort = defaultPort(edge.ToPort, "in")
		if !registry.hasPort(from.Type, edge.FromPort, true) || !registry.hasPort(to.Type, edge.ToPort, false) {
			return nil, fmt.Errorf("incompatible edge ports on %s -> %s", edge.From, edge.To)
		}
		id := edgeID(edge)
		if len(id) > 128 || seenEdge[id] {
			return nil, errors.New("duplicate or oversized edge ID")
		}
		seenEdge[id] = true
		c.edgeIDByKey[edge.From+"|"+edge.FromPort+"|"+edge.To+"|"+edge.ToPort] = id
		if from.Type != "parallel" {
			key := edge.From + "|" + edge.FromPort
			outPortCount[key]++
			if outPortCount[key] > 1 && from.Type != "join" {
				return nil, fmt.Errorf("multiple outgoing edges from %s port %s", edge.From, edge.FromPort)
			}
		}
		if to.Type == "join" && edge.ToPort != "in" {
			return nil, errors.New("join node only accepts port in")
		}
		c.out[edge.From] = append(c.out[edge.From], edge)
		c.in[edge.To] = append(c.in[edge.To], edge)
	}

	// Every enabled node must be reachable from the trigger.
	reachable := map[string]bool{c.triggerID: true}
	queue := []string{c.triggerID}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		for _, edge := range c.out[id] {
			if !reachable[edge.To] {
				reachable[edge.To] = true
				queue = append(queue, edge.To)
			}
		}
	}
	for _, node := range def.Nodes {
		if !node.Disabled && !reachable[node.ID] {
			return nil, fmt.Errorf("unreachable node %s", node.ID)
		}
	}
	if len(c.in[c.triggerID]) > 0 {
		return nil, errors.New("trigger node cannot have incoming edges")
	}

	// Strongly connected components: every graph cycle must contain exactly
	// one loop node and must be bounded by its max_iterations.
	components := stronglyConnected(c)
	assignedCycleNodes := map[string]string{}
	for _, component := range components {
		cyclic := len(component) > 1
		if len(component) == 1 {
			for _, edge := range c.out[component[0]] {
				if edge.To == component[0] {
					cyclic = true
				}
			}
		}
		if !cyclic {
			continue
		}
		set := map[string]bool{}
		loopID := ""
		loopCount := 0
		for _, id := range component {
			set[id] = true
			if c.byID[id].Type == "loop" {
				loopCount++
				loopID = id
			}
		}
		if loopCount != 1 {
			return nil, errors.New("workflow cycle requires exactly one loop node")
		}
		for id := range set {
			if other, exists := assignedCycleNodes[id]; exists && other != loopID {
				return nil, errors.New("nested or overlapping loop cycles are not supported")
			}
			assignedCycleNodes[id] = loopID
		}
		bodyTarget := false
		doneTarget := false
		for _, edge := range c.out[loopID] {
			if edge.FromPort == "body" && set[edge.To] {
				bodyTarget = true
			}
			if edge.FromPort == "done" {
				doneTarget = true
			}
		}
		if !bodyTarget || !doneTarget {
			return nil, fmt.Errorf("loop %s requires body and done edges", loopID)
		}
		c.loopCycles[loopID] = set
		c.cycleIn[loopID] = map[string]bool{}
	}
	// Mark cycle back-edges: edges entering a loop node from inside its SCC.
	for _, edge := range def.Edges {
		if set, ok := c.loopCycles[edge.To]; ok && set[edge.From] {
			if c.cycleIn[edge.To] == nil {
				c.cycleIn[edge.To] = map[string]bool{}
			}
			c.cycleIn[edge.To][edge.From+"|"+edge.To] = true
		}
	}
	return c, nil
}

func isMissingPathError(err error) bool {
	return err != nil && strings.Contains(err.Error(), "condition path required")
}

func nodesAsAny(nodes []Node) []any {
	out := make([]any, len(nodes))
	for i, node := range nodes {
		out[i] = map[string]any{"id": node.ID, "config": node.Config}
	}
	return out
}

func validateNodeConfig(node Node, spec NodeSpec) error {
	if len(spec.ConfigSchema) > 0 {
		schema, err := structured.Parse(spec.ConfigSchema)
		if err != nil {
			return errors.New("invalid registered node schema")
		}
		config := node.Config
		if config == nil {
			config = map[string]any{}
		}
		raw, err := json.Marshal(config)
		if err != nil || len(raw) > 64*1024 {
			return errors.New("node configuration too large or invalid")
		}
		if _, err := schema.Validate(raw); err != nil {
			return fmt.Errorf("invalid configuration: %w", err)
		}
	}
	if node.Type == "switch" {
		cases, _ := node.Config["cases"].([]any)
		if len(cases) < 1 || len(cases) > 5 {
			return errors.New("switch requires 1-5 cases")
		}
		ports := map[string]bool{}
		for i, item := range cases {
			entry, ok := item.(map[string]any)
			if !ok {
				return errors.New("invalid switch case")
			}
			condition, ok := entry["condition"].(map[string]any)
			if !ok {
				return errors.New("switch case requires condition")
			}
			if _, err := validateConditionStructure(condition); err != nil {
				return err
			}
			port, _ := entry["port"].(string)
			if port == "" {
				port = fmt.Sprintf("case_%d", i+1)
			}
			if !regexp.MustCompile(`^(default|case_[1-5])$`).MatchString(port) || ports[port] {
				return errors.New("invalid or duplicate switch case port")
			}
			ports[port] = true
		}
	}
	return nil
}

func validateConditionStructure(condition map[string]any) (bool, error) {
	// Static shape validation uses a sentinel root where every path resolves.
	if condition == nil {
		return false, errors.New("condition required")
	}
	if all, ok := condition["all"].([]any); ok {
		for _, item := range all {
			child, ok := item.(map[string]any)
			if !ok {
				return false, errors.New("invalid all condition")
			}
			if _, err := validateConditionStructure(child); err != nil {
				return false, err
			}
		}
		return true, nil
	}
	if anyList, ok := condition["any"].([]any); ok {
		for _, item := range anyList {
			child, ok := item.(map[string]any)
			if !ok {
				return false, errors.New("invalid any condition")
			}
			if _, err := validateConditionStructure(child); err != nil {
				return false, err
			}
		}
		return true, nil
	}
	if not, ok := condition["not"].(map[string]any); ok {
		return validateConditionStructure(not)
	}
	if _, ok := condition["path"].(string); !ok {
		return false, errors.New("condition path required")
	}
	operator, _ := condition["operator"].(string)
	switch operator {
	case "", "exists", "not_exists", "truthy", "equals", "not_equals", "greater_than", "gte", "less_than", "lte", "contains", "not_contains", "starts_with", "ends_with", "in", "not_in":
		return true, nil
	default:
		return false, errors.New("unsupported condition operator")
	}
}

func stronglyConnected(c *compiled) [][]string {
	index := 0
	indexes := map[string]int{}
	low := map[string]int{}
	onStack := map[string]bool{}
	stack := []string{}
	components := [][]string{}
	ids := make([]string, 0, len(c.byID))
	for id := range c.byID {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return c.order[ids[i]] < c.order[ids[j]] })
	var strongConnect func(string)
	strongConnect = func(v string) {
		indexes[v] = index
		low[v] = index
		index++
		stack = append(stack, v)
		onStack[v] = true
		for _, edge := range c.out[v] {
			w := edge.To
			if _, visited := indexes[w]; !visited {
				strongConnect(w)
				low[v] = min(low[v], low[w])
			} else if onStack[w] {
				low[v] = min(low[v], indexes[w])
			}
		}
		if low[v] == indexes[v] {
			component := []string{}
			for {
				w := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[w] = false
				component = append(component, w)
				if w == v {
					break
				}
			}
			components = append(components, component)
		}
	}
	for _, id := range ids {
		if _, visited := indexes[id]; !visited {
			strongConnect(id)
		}
	}
	return components
}
