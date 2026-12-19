// Package structured validates model output against a bounded JSON Schema
// subset before any business service consumes it.
package structured

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	MaxSchemaBytes = 64 * 1024
	MaxDataBytes   = 1024 * 1024
	maxDepth       = 32
	maxNodes       = 512
)

type ValidationError struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

func (e *ValidationError) Error() string {
	if e.Path == "" {
		return e.Message
	}
	return e.Path + ": " + e.Message
}

type Schema struct {
	Version string
	Raw     json.RawMessage
	root    any
}

// Parse compiles a schema. A version can be attached via ParseVersioned.
func Parse(raw []byte) (Schema, error) {
	return parse(raw, "")
}

// VersionedSchema is the import/export wrapper for versioned output schemas.
type VersionedSchema struct {
	Version string          `json:"version"`
	Schema  json.RawMessage `json:"schema"`
}

func ParseVersioned(raw []byte) (Schema, error) {
	var wrapped VersionedSchema
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&wrapped); err != nil {
		return Schema{}, errors.New("invalid versioned schema wrapper")
	}
	if strings.TrimSpace(wrapped.Version) == "" || len(wrapped.Version) > 32 {
		return Schema{}, errors.New("schema version required")
	}
	return parse(wrapped.Schema, wrapped.Version)
}

func parse(raw []byte, version string) (Schema, error) {
	if len(raw) == 0 || len(raw) > MaxSchemaBytes {
		return Schema{}, errors.New("schema empty or too large")
	}
	var root any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&root); err != nil {
		return Schema{}, errors.New("invalid JSON schema")
	}
	if err := dec.Decode(new(any)); !errors.Is(err, io.EOF) {
		return Schema{}, errors.New("trailing schema content")
	}
	n := 0
	if err := checkSchema(root, 0, &n); err != nil {
		return Schema{}, err
	}
	return Schema{Version: version, Raw: append(json.RawMessage(nil), raw...), root: root}, nil
}

func checkSchema(node any, depth int, nodes *int) error {
	*nodes++
	if depth > maxDepth || *nodes > maxNodes {
		return errors.New("schema complexity limit exceeded")
	}
	switch s := node.(type) {
	case bool:
		return nil
	case map[string]any:
		for k, v := range s {
			switch k {
			case "type":
				switch t := v.(type) {
				case string:
					if !validType(t) {
						return fmt.Errorf("invalid schema type %q", t)
					}
				case []any:
					if len(t) == 0 || len(t) > 8 {
						return errors.New("invalid type union")
					}
					for _, item := range t {
						name, ok := item.(string)
						if !ok || !validType(name) {
							return errors.New("invalid type union member")
						}
					}
				default:
					return errors.New("schema type must be string or array")
				}
			case "properties", "$defs", "definitions", "patternProperties":
				obj, ok := v.(map[string]any)
				if !ok || len(obj) > 128 {
					return errors.New("invalid schema properties map")
				}
				for _, child := range obj {
					if err := checkSchema(child, depth+1, nodes); err != nil {
						return err
					}
				}
			case "items", "additionalProperties", "not", "if", "then", "else", "contains":
				if err := checkSchema(v, depth+1, nodes); err != nil {
					return err
				}
			case "allOf", "anyOf", "oneOf":
				list, ok := v.([]any)
				if !ok || len(list) == 0 || len(list) > 32 {
					return errors.New("invalid schema combinator")
				}
				for _, child := range list {
					if err := checkSchema(child, depth+1, nodes); err != nil {
						return err
					}
				}
			case "required":
				list, ok := v.([]any)
				if !ok || len(list) > 128 {
					return errors.New("invalid required list")
				}
				for _, item := range list {
					if _, ok := item.(string); !ok {
						return errors.New("required entries must be strings")
					}
				}
			case "enum":
				list, ok := v.([]any)
				if !ok || len(list) == 0 || len(list) > 128 {
					return errors.New("invalid enum")
				}
			case "minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "multipleOf":
				if _, err := numberValue(v); err != nil {
					return errors.New("invalid numeric schema constraint")
				}
			case "minLength", "maxLength", "minItems", "maxItems", "minProperties", "maxProperties":
				if _, err := nonNegativeInt(v); err != nil {
					return errors.New("invalid schema size constraint")
				}
			case "pattern":
				text, ok := v.(string)
				if !ok || len(text) > 512 {
					return errors.New("invalid pattern")
				}
				if _, err := regexp.Compile(text); err != nil {
					return errors.New("invalid pattern")
				}
			case "uniqueItems", "readOnly", "writeOnly", "deprecated":
				if _, ok := v.(bool); !ok {
					return errors.New("invalid boolean schema keyword")
				}
			case "$ref":
				ref, ok := v.(string)
				if !ok || !strings.HasPrefix(ref, "#/") || len(ref) > 256 {
					return errors.New("only local schema refs are supported")
				}
			case "$schema", "$id", "title", "description", "format", "default", "examples", "const":
			default:
				return fmt.Errorf("unsupported schema keyword %q", k)
			}
		}
		return nil
	default:
		return errors.New("schema must be object or boolean")
	}
}

func validType(t string) bool {
	switch t {
	case "object", "array", "string", "number", "integer", "boolean", "null":
		return true
	default:
		return false
	}
}

func nonNegativeInt(v any) (int, error) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, errors.New("not a number")
	}
	i, err := strconv.ParseInt(n.String(), 10, 64)
	if err != nil || i < 0 || i > 1_000_000 {
		return 0, errors.New("invalid integer")
	}
	return int(i), nil
}

func numberValue(v any) (float64, error) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, errors.New("not a number")
	}
	f, err := strconv.ParseFloat(n.String(), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, errors.New("invalid number")
	}
	return f, nil
}

// Validate validates raw JSON output and returns the decoded value on success.
func (s Schema) Validate(raw []byte) (any, error) {
	if s.root == nil {
		return nil, errors.New("schema not compiled")
	}
	if len(bytes.TrimSpace(raw)) == 0 || len(raw) > MaxDataBytes {
		return nil, &ValidationError{Path: "$", Message: "output empty or too large"}
	}
	var value any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&value); err != nil {
		return nil, &ValidationError{Path: "$", Message: "invalid JSON output"}
	}
	if err := dec.Decode(new(any)); !errors.Is(err, io.EOF) {
		return nil, &ValidationError{Path: "$", Message: "trailing JSON output"}
	}
	if err := s.validateValue(s.root, value, "$", 0); err != nil {
		return nil, err
	}
	return value, nil
}

func (s Schema) validateValue(schema any, value any, path string, depth int) error {
	if depth > maxDepth+4 {
		return &ValidationError{Path: path, Message: "validation depth exceeded"}
	}
	if b, ok := schema.(bool); ok {
		if b {
			return nil
		}
		return &ValidationError{Path: path, Message: "value rejected by schema"}
	}
	m, ok := schema.(map[string]any)
	if !ok {
		return &ValidationError{Path: path, Message: "invalid schema node"}
	}
	if ref, ok := m["$ref"].(string); ok {
		target, err := s.resolveRef(ref)
		if err != nil {
			return &ValidationError{Path: path, Message: err.Error()}
		}
		if err := s.validateValue(target, value, path, depth+1); err != nil {
			return err
		}
	}
	if types, ok := m["type"]; ok && !matchesType(types, value) {
		return &ValidationError{Path: path, Message: fmt.Sprintf("expected %v", types)}
	}
	if enum, ok := m["enum"].([]any); ok {
		matched := false
		for _, allowed := range enum {
			if jsonEqual(allowed, value) {
				matched = true
				break
			}
		}
		if !matched {
			return &ValidationError{Path: path, Message: "value is not in enum"}
		}
	}
	if constant, ok := m["const"]; ok && !jsonEqual(constant, value) {
		return &ValidationError{Path: path, Message: "value does not match const"}
	}
	if all, ok := m["allOf"].([]any); ok {
		for _, sub := range all {
			if err := s.validateValue(sub, value, path, depth+1); err != nil {
				return err
			}
		}
	}
	if anyList, ok := m["anyOf"].([]any); ok {
		matches := 0
		for _, sub := range anyList {
			if s.validateValue(sub, value, path, depth+1) == nil {
				matches++
			}
		}
		if matches == 0 {
			return &ValidationError{Path: path, Message: "value matches no anyOf schema"}
		}
	}
	if oneList, ok := m["oneOf"].([]any); ok {
		matches := 0
		for _, sub := range oneList {
			if s.validateValue(sub, value, path, depth+1) == nil {
				matches++
			}
		}
		if matches != 1 {
			return &ValidationError{Path: path, Message: "value must match exactly one oneOf schema"}
		}
	}
	if notSchema, ok := m["not"]; ok && s.validateValue(notSchema, value, path, depth+1) == nil {
		return &ValidationError{Path: path, Message: "value matches forbidden schema"}
	}
	switch v := value.(type) {
	case map[string]any:
		if err := s.validateObject(m, v, path, depth); err != nil {
			return err
		}
	case []any:
		if err := s.validateArray(m, v, path, depth); err != nil {
			return err
		}
	case string:
		if err := validateString(m, v, path); err != nil {
			return err
		}
	case json.Number:
		if err := validateNumber(m, v, path); err != nil {
			return err
		}
	}
	return nil
}

func (s Schema) resolveRef(ref string) (any, error) {
	parts := strings.Split(strings.TrimPrefix(ref, "#/"), "/")
	var node any = s.root
	for _, raw := range parts {
		part := strings.ReplaceAll(strings.ReplaceAll(raw, "~1", "/"), "~0", "~")
		obj, ok := node.(map[string]any)
		if !ok {
			return nil, errors.New("unresolvable local schema ref")
		}
		node, ok = obj[part]
		if !ok {
			return nil, errors.New("unresolvable local schema ref")
		}
	}
	return node, nil
}

func (s Schema) validateObject(m map[string]any, obj map[string]any, path string, depth int) error {
	if n, ok := m["minProperties"]; ok {
		min, _ := nonNegativeInt(n)
		if len(obj) < min {
			return &ValidationError{Path: path, Message: "too few properties"}
		}
	}
	if n, ok := m["maxProperties"]; ok {
		max, _ := nonNegativeInt(n)
		if len(obj) > max {
			return &ValidationError{Path: path, Message: "too many properties"}
		}
	}
	if required, ok := m["required"].([]any); ok {
		for _, name := range required {
			key := name.(string)
			if _, exists := obj[key]; !exists {
				return &ValidationError{Path: childPath(path, key), Message: "required property missing"}
			}
		}
	}
	props, _ := m["properties"].(map[string]any)
	for key, val := range obj {
		child := childPath(path, key)
		if propSchema, ok := props[key]; ok {
			if err := s.validateValue(propSchema, val, child, depth+1); err != nil {
				return err
			}
			continue
		}
		if patterns, ok := m["patternProperties"].(map[string]any); ok {
			matched := false
			for pattern, sub := range patterns {
				re, err := regexp.Compile(pattern)
				if err == nil && re.MatchString(key) {
					matched = true
					if err := s.validateValue(sub, val, child, depth+1); err != nil {
						return err
					}
				}
			}
			if matched {
				continue
			}
		}
		if additional, ok := m["additionalProperties"]; ok {
			if allowed, isBool := additional.(bool); isBool {
				if !allowed {
					return &ValidationError{Path: child, Message: "additional property not allowed"}
				}
			} else if err := s.validateValue(additional, val, child, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s Schema) validateArray(m map[string]any, arr []any, path string, depth int) error {
	if n, ok := m["minItems"]; ok {
		min, _ := nonNegativeInt(n)
		if len(arr) < min {
			return &ValidationError{Path: path, Message: "too few items"}
		}
	}
	if n, ok := m["maxItems"]; ok {
		max, _ := nonNegativeInt(n)
		if len(arr) > max {
			return &ValidationError{Path: path, Message: "too many items"}
		}
	}
	if unique, _ := m["uniqueItems"].(bool); unique {
		if len(arr) > 10000 {
			return &ValidationError{Path: path, Message: "uniqueItems array too large to validate"}
		}
		for i := 1; i < len(arr); i++ {
			for j := 0; j < i; j++ {
				if jsonEqual(arr[i], arr[j]) {
					return &ValidationError{Path: fmt.Sprintf("%s[%d]", path, i), Message: "duplicate item"}
				}
			}
		}
	}
	if items, ok := m["items"]; ok {
		for i, item := range arr {
			if err := s.validateValue(items, item, fmt.Sprintf("%s[%d]", path, i), depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateString(m map[string]any, v, path string) error {
	n := utf8.RuneCountInString(v)
	if min, ok := m["minLength"]; ok {
		value, _ := nonNegativeInt(min)
		if n < value {
			return &ValidationError{Path: path, Message: "string too short"}
		}
	}
	if max, ok := m["maxLength"]; ok {
		value, _ := nonNegativeInt(max)
		if n > value {
			return &ValidationError{Path: path, Message: "string too long"}
		}
	}
	if pattern, ok := m["pattern"].(string); ok {
		if re, err := regexp.Compile(pattern); err == nil && !re.MatchString(v) {
			return &ValidationError{Path: path, Message: "string does not match pattern"}
		}
	}
	return nil
}

func validateNumber(m map[string]any, number json.Number, path string) error {
	text := number.String()
	f, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return &ValidationError{Path: path, Message: "number out of range"}
	}
	check := func(key string, cmp func(a, b float64) bool, message string) error {
		if constraint, ok := m[key]; ok {
			b, _ := numberValue(constraint)
			if !cmp(f, b) {
				return &ValidationError{Path: path, Message: message}
			}
		}
		return nil
	}
	if err := check("minimum", func(a, b float64) bool { return a >= b }, "number below minimum"); err != nil {
		return err
	}
	if err := check("maximum", func(a, b float64) bool { return a <= b }, "number above maximum"); err != nil {
		return err
	}
	if err := check("exclusiveMinimum", func(a, b float64) bool { return a > b }, "number below exclusive minimum"); err != nil {
		return err
	}
	if err := check("exclusiveMaximum", func(a, b float64) bool { return a < b }, "number above exclusive maximum"); err != nil {
		return err
	}
	if multiple, ok := m["multipleOf"]; ok {
		b, _ := numberValue(multiple)
		if b <= 0 {
			return &ValidationError{Path: path, Message: "invalid multipleOf"}
		}
		q := f / b
		if math.Abs(q-math.Round(q)) > 1e-9 {
			return &ValidationError{Path: path, Message: "number is not a multipleOf value"}
		}
	}
	return nil
}

func matchesType(types any, value any) bool {
	check := func(t string) bool {
		switch t {
		case "null":
			return value == nil
		case "boolean":
			_, ok := value.(bool)
			return ok
		case "string":
			_, ok := value.(string)
			return ok
		case "array":
			_, ok := value.([]any)
			return ok
		case "object":
			_, ok := value.(map[string]any)
			return ok
		case "number":
			_, ok := value.(json.Number)
			return ok
		case "integer":
			n, ok := value.(json.Number)
			if !ok {
				return false
			}
			r, ok := new(big.Rat).SetString(n.String())
			return ok && r.IsInt()
		default:
			return false
		}
	}
	switch t := types.(type) {
	case string:
		return check(t)
	case []any:
		for _, item := range t {
			if name, ok := item.(string); ok && check(name) {
				return true
			}
		}
	}
	return false
}

func jsonEqual(a, b any) bool {
	if af, ok := a.(json.Number); ok {
		if bf, ok := b.(json.Number); ok {
			ar, aok := new(big.Rat).SetString(af.String())
			br, bok := new(big.Rat).SetString(bf.String())
			return aok && bok && ar.Cmp(br) == 0
		}
		return false
	}
	return reflect.DeepEqual(a, b)
}

func childPath(base, key string) string {
	if regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`).MatchString(key) {
		return base + "." + key
	}
	return base + "[" + strconv.Quote(key) + "]"
}
