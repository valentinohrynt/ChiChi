package crm

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
)

var (
	advancedIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
	fieldPathPattern  = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,128}$`)
)

type FieldType string

const (
	FieldText         FieldType = "text"
	FieldNumber       FieldType = "number"
	FieldBoolean      FieldType = "boolean"
	FieldDate         FieldType = "date"
	FieldDateTime     FieldType = "datetime"
	FieldSingleSelect FieldType = "single_select"
	FieldMultiSelect  FieldType = "multi_select"
	FieldURL          FieldType = "url"
)

type FieldDefinition struct {
	ID        string    `json:"id"`
	Workspace string    `json:"workspace"`
	Name      string    `json:"name"`
	Type      FieldType `json:"type"`
	Options   []string  `json:"options,omitempty"`
	Required  bool      `json:"required,omitempty"`
	Revision  string    `json:"revision,omitempty"`
}

func (f FieldDefinition) Validate() error {
	if !advancedIDPattern.MatchString(f.ID) || strings.TrimSpace(f.Workspace) == "" || len(f.Workspace) > 64 || strings.TrimSpace(f.Name) == "" || len(f.Name) > 120 {
		return errors.New("invalid CRM field identity")
	}
	switch f.Type {
	case FieldText, FieldNumber, FieldBoolean, FieldDate, FieldDateTime, FieldURL:
		if len(f.Options) > 0 {
			return errors.New("options only valid for select fields")
		}
	case FieldSingleSelect, FieldMultiSelect:
		if len(f.Options) == 0 || len(f.Options) > 100 {
			return errors.New("select fields require 1-100 options")
		}
		seen := map[string]bool{}
		for _, option := range f.Options {
			if strings.TrimSpace(option) == "" || len(option) > 100 || seen[option] {
				return errors.New("invalid or duplicate field option")
			}
			seen[option] = true
		}
	default:
		return errors.New("unsupported custom field type")
	}
	return nil
}

// ValidateFieldValue validates a typed custom field value. Values are stored
// as JSON and never interpreted as SQL or code.
func ValidateFieldValue(def FieldDefinition, value any) error {
	if err := def.Validate(); err != nil {
		return err
	}
	if value == nil {
		if def.Required {
			return errors.New("required field cannot be empty")
		}
		return nil
	}
	switch def.Type {
	case FieldText:
		text, ok := value.(string)
		if !ok || len([]rune(text)) > 4000 {
			return errors.New("text field must be a string up to 4000 characters")
		}
	case FieldNumber:
		switch v := value.(type) {
		case float64:
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return errors.New("invalid number")
			}
		case int, int64, json.Number:
		default:
			return errors.New("number field must be numeric")
		}
	case FieldBoolean:
		if _, ok := value.(bool); !ok {
			return errors.New("boolean field must be true or false")
		}
	case FieldDate:
		text, ok := value.(string)
		if !ok {
			return errors.New("date field must be YYYY-MM-DD")
		}
		if _, err := time.Parse("2006-01-02", text); err != nil {
			return errors.New("date field must be YYYY-MM-DD")
		}
	case FieldDateTime:
		text, ok := value.(string)
		if !ok {
			return errors.New("datetime field must be RFC3339")
		}
		if _, err := time.Parse(time.RFC3339, text); err != nil {
			return errors.New("datetime field must be RFC3339")
		}
	case FieldURL:
		text, ok := value.(string)
		if !ok || len(text) > 2048 {
			return errors.New("URL field invalid")
		}
		u, err := url.Parse(text)
		if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil {
			return errors.New("URL field requires http(s) URL without credentials")
		}
	case FieldSingleSelect:
		text, ok := value.(string)
		if !ok || !containsOption(def.Options, text) {
			return errors.New("single select value not in options")
		}
	case FieldMultiSelect:
		values, ok := value.([]any)
		if !ok {
			if stringsList, okList := value.([]string); okList {
				values = make([]any, len(stringsList))
				for i, item := range stringsList {
					values[i] = item
				}
			} else {
				return errors.New("multi select requires an array")
			}
		}
		if len(values) > 20 {
			return errors.New("too many multi-select values")
		}
		seen := map[string]bool{}
		for _, item := range values {
			text, ok := item.(string)
			if !ok || !containsOption(def.Options, text) || seen[text] {
				return errors.New("invalid or duplicate multi-select value")
			}
			seen[text] = true
		}
	}
	return nil
}

func containsOption(options []string, value string) bool {
	for _, option := range options {
		if option == value {
			return true
		}
	}
	return false
}

type FieldValue struct {
	Workspace string    `json:"workspace"`
	Scope     string    `json:"scope"`
	FieldID   string    `json:"field_id"`
	Value     any       `json:"value"`
	Revision  string    `json:"revision,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}

type ScoringCondition struct {
	Field    string `json:"field"`
	Operator string `json:"operator"`
	Value    any    `json:"value,omitempty"`
	Points   int    `json:"points"`
}

type ScoringRule struct {
	ID         string             `json:"id"`
	Workspace  string             `json:"workspace"`
	Name       string             `json:"name"`
	Enabled    bool               `json:"enabled"`
	Conditions []ScoringCondition `json:"conditions"`
	Revision   string             `json:"revision,omitempty"`
}

func validConditionOperator(op string) bool {
	switch op {
	case "equals", "not_equals", "contains", "not_contains", "exists", "not_exists", "gt", "gte", "lt", "lte", "in", "not_in":
		return true
	default:
		return false
	}
}

func (r ScoringRule) Validate() error {
	if !advancedIDPattern.MatchString(r.ID) || strings.TrimSpace(r.Workspace) == "" || strings.TrimSpace(r.Name) == "" || len(r.Name) > 120 || len(r.Conditions) == 0 || len(r.Conditions) > 20 {
		return errors.New("invalid lead scoring rule")
	}
	totalPoints := 0
	for _, condition := range r.Conditions {
		if !fieldPathPattern.MatchString(condition.Field) || !validConditionOperator(condition.Operator) || condition.Points < -1000 || condition.Points > 1000 {
			return errors.New("invalid scoring condition")
		}
		totalPoints += condition.Points
	}
	if totalPoints == 0 {
		return errors.New("scoring rule must change score")
	}
	return nil
}

type LeadFeatures struct {
	Stage        string         `json:"stage,omitempty"`
	Labels       []string       `json:"labels,omitempty"`
	Fields       map[string]any `json:"fields,omitempty"`
	Events       []string       `json:"events,omitempty"`
	MessageCount int            `json:"message_count,omitempty"`
	RevenueMinor int64          `json:"revenue_minor,omitempty"`
}

type ScoreContribution struct {
	RuleID string `json:"rule_id"`
	Field  string `json:"field"`
	Points int    `json:"points"`
	Reason string `json:"reason"`
}

type ScoreResult struct {
	Score         int                 `json:"score"`
	Contributions []ScoreContribution `json:"contributions"`
	EvaluatedAt   time.Time           `json:"evaluated_at"`
}

func featureRoot(f LeadFeatures) map[string]any {
	root := map[string]any{
		"stage": f.Stage, "labels": f.Labels, "events": f.Events, "message_count": f.MessageCount,
		"revenue_minor": f.RevenueMinor, "fields": f.Fields,
	}
	for key, value := range f.Fields {
		if _, exists := root[key]; !exists {
			root[key] = value
		}
	}
	return root
}

func lookupFeature(root any, path string) (any, bool) {
	current := root
	for _, part := range strings.Split(path, ".") {
		object, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		current, ok = object[part]
		if !ok {
			return nil, false
		}
	}
	return current, true
}

func numberValue(v any) (float64, bool) {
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

func equalValue(a, b any) bool {
	if af, ok := numberValue(a); ok {
		if bf, ok := numberValue(b); ok {
			return af == bf
		}
	}
	ar, _ := json.Marshal(a)
	br, _ := json.Marshal(b)
	return string(ar) == string(br)
}

func matchFeature(root map[string]any, condition ScoringCondition) (bool, string) {
	actual, exists := lookupFeature(root, condition.Field)
	switch condition.Operator {
	case "exists":
		return exists, "exists"
	case "not_exists":
		return !exists, "not exists"
	case "equals":
		return exists && equalValue(actual, condition.Value), "equals"
	case "not_equals":
		return !exists || !equalValue(actual, condition.Value), "not equals"
	case "contains", "not_contains":
		found := false
		if exists {
			if text, ok := actual.(string); ok {
				if part, ok := condition.Value.(string); ok {
					found = strings.Contains(strings.ToLower(text), strings.ToLower(part))
				}
			} else if list, ok := actual.([]string); ok {
				for _, item := range list {
					if equalValue(item, condition.Value) {
						found = true
					}
				}
			} else if list, ok := actual.([]any); ok {
				for _, item := range list {
					if equalValue(item, condition.Value) {
						found = true
					}
				}
			}
		}
		if condition.Operator == "not_contains" {
			return !found, "not contains"
		}
		return found, "contains"
	case "gt", "gte", "lt", "lte":
		if !exists {
			return false, "missing numeric value"
		}
		a, ok1 := numberValue(actual)
		b, ok2 := numberValue(condition.Value)
		if !ok1 || !ok2 {
			return false, "non-numeric comparison"
		}
		switch condition.Operator {
		case "gt":
			return a > b, "greater than"
		case "gte":
			return a >= b, "greater or equal"
		case "lt":
			return a < b, "less than"
		default:
			return a <= b, "less or equal"
		}
	case "in", "not_in":
		found := false
		if values, ok := condition.Value.([]any); ok {
			for _, item := range values {
				if exists && equalValue(actual, item) {
					found = true
				}
			}
		} else if values, ok := condition.Value.([]string); ok {
			for _, item := range values {
				if exists && equalValue(actual, item) {
					found = true
				}
			}
		}
		if condition.Operator == "not_in" {
			return !found, "not in set"
		}
		return found, "in set"
	}
	return false, "unsupported operator"
}

// EvaluateLeadScore is deterministic and rule-based. The score is bounded to
// 0..100 so misconfigured rules cannot produce unbounded values.
func EvaluateLeadScore(rules []ScoringRule, features LeadFeatures) ScoreResult {
	root := featureRoot(features)
	result := ScoreResult{EvaluatedAt: time.Now().UTC()}
	score := 0
	for _, rule := range rules {
		if !rule.Enabled {
			continue
		}
		matched := true
		for _, condition := range rule.Conditions {
			ok, _ := matchFeature(root, condition)
			if !ok {
				matched = false
				break
			}
		}
		if !matched {
			continue
		}
		for _, condition := range rule.Conditions {
			score += condition.Points
			result.Contributions = append(result.Contributions, ScoreContribution{RuleID: rule.ID, Field: condition.Field, Points: condition.Points, Reason: rule.Name + ": " + condition.Operator})
		}
	}
	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}
	result.Score = score
	return result
}

type AILeadScorer interface {
	Score(ctx context.Context, features LeadFeatures, rules []ScoringRule) (ScoreResult, error)
}

type LeadScoreRecord struct {
	ID            int64               `json:"id,omitempty"`
	Workspace     string              `json:"workspace"`
	Scope         string              `json:"scope"`
	Score         int                 `json:"score"`
	Source        string              `json:"source"` // rules, ai, manual
	Contributions []ScoreContribution `json:"contributions,omitempty"`
	Actor         string              `json:"actor,omitempty"`
	Reason        string              `json:"reason,omitempty"`
	CreatedAt     time.Time           `json:"created_at"`
}

type SegmentCondition struct {
	Field    string `json:"field"`
	Operator string `json:"operator"`
	Value    any    `json:"value,omitempty"`
}

type SegmentFilter struct {
	Stages       []string           `json:"stages,omitempty"`
	Labels       []string           `json:"labels,omitempty"`
	Conditions   []SegmentCondition `json:"conditions,omitempty"`
	AnyCondition bool               `json:"any_condition,omitempty"`
	MinScore     *int               `json:"min_score,omitempty"`
	MaxScore     *int               `json:"max_score,omitempty"`
	Consent      *bool              `json:"consent,omitempty"`
}

func (f SegmentFilter) Validate() error {
	if len(f.Stages) == 0 && len(f.Labels) == 0 && len(f.Conditions) == 0 && f.MinScore == nil && f.MaxScore == nil && f.Consent == nil {
		return errors.New("empty segment filter")
	}
	for _, stage := range f.Stages {
		if !ValidStage(stage) {
			return errors.New("invalid segment stage")
		}
	}
	for _, label := range f.Labels {
		if !ValidLabel(label) {
			return errors.New("invalid segment label")
		}
	}
	if len(f.Conditions) > 50 {
		return errors.New("too many segment conditions")
	}
	for _, condition := range f.Conditions {
		if !fieldPathPattern.MatchString(condition.Field) || !validConditionOperator(condition.Operator) {
			return errors.New("invalid segment condition")
		}
	}
	if f.MinScore != nil && (*f.MinScore < 0 || *f.MinScore > 100) || f.MaxScore != nil && (*f.MaxScore < 0 || *f.MaxScore > 100) {
		return errors.New("segment score range invalid")
	}
	if f.MinScore != nil && f.MaxScore != nil && *f.MinScore > *f.MaxScore {
		return errors.New("segment min score exceeds max score")
	}
	return nil
}

type SegmentCustomer struct {
	Scope   string         `json:"scope"`
	Stage   string         `json:"stage"`
	Labels  []string       `json:"labels,omitempty"`
	Fields  map[string]any `json:"fields,omitempty"`
	Score   *int           `json:"score,omitempty"`
	Consent *bool          `json:"consent,omitempty"`
}

func (c SegmentCustomer) root() map[string]any {
	root := map[string]any{"stage": c.Stage, "labels": c.Labels, "fields": c.Fields}
	if c.Score != nil {
		root["score"] = *c.Score
	}
	for key, value := range c.Fields {
		if _, exists := root[key]; !exists {
			root[key] = value
		}
	}
	return root
}

func (f SegmentFilter) Matches(customer SegmentCustomer) bool {
	if len(f.Stages) > 0 {
		found := false
		for _, stage := range f.Stages {
			if stage == customer.Stage {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	for _, label := range f.Labels {
		if !containsStringValue(customer.Labels, label) {
			return false
		}
	}
	if f.MinScore != nil && (customer.Score == nil || *customer.Score < *f.MinScore) {
		return false
	}
	if f.MaxScore != nil && (customer.Score == nil || *customer.Score > *f.MaxScore) {
		return false
	}
	if f.Consent != nil && (customer.Consent == nil || *customer.Consent != *f.Consent) {
		return false
	}
	if len(f.Conditions) == 0 {
		return true
	}
	root := customer.root()
	if f.AnyCondition {
		for _, condition := range f.Conditions {
			if ok, _ := matchFeature(root, ScoringCondition{Field: condition.Field, Operator: condition.Operator, Value: condition.Value}); ok {
				return true
			}
		}
		return false
	}
	for _, condition := range f.Conditions {
		if ok, _ := matchFeature(root, ScoringCondition{Field: condition.Field, Operator: condition.Operator, Value: condition.Value}); !ok {
			return false
		}
	}
	return true
}

func containsStringValue(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

type Segment struct {
	ID        string        `json:"id"`
	Workspace string        `json:"workspace"`
	Name      string        `json:"name"`
	Filter    SegmentFilter `json:"filter"`
	Revision  string        `json:"revision,omitempty"`
}

func (s Segment) Validate() error {
	if !advancedIDPattern.MatchString(s.ID) || strings.TrimSpace(s.Workspace) == "" || strings.TrimSpace(s.Name) == "" || len(s.Name) > 120 {
		return errors.New("invalid segment")
	}
	return s.Filter.Validate()
}

type PipelineStage struct {
	ID                 string   `json:"id"`
	Name               string   `json:"name"`
	Order              int      `json:"order"`
	RequiredFields     []string `json:"required_fields,omitempty"`
	AllowedTransitions []string `json:"allowed_transitions,omitempty"`
}

type PipelineDefinition struct {
	ID        string          `json:"id"`
	Workspace string          `json:"workspace"`
	Name      string          `json:"name"`
	Stages    []PipelineStage `json:"stages"`
	Revision  string          `json:"revision,omitempty"`
}

func (p PipelineDefinition) Validate() error {
	if !advancedIDPattern.MatchString(p.ID) || strings.TrimSpace(p.Workspace) == "" || strings.TrimSpace(p.Name) == "" || len(p.Name) > 120 || len(p.Stages) == 0 || len(p.Stages) > 50 {
		return errors.New("invalid pipeline definition")
	}
	stages := map[string]PipelineStage{}
	orders := map[int]bool{}
	for _, stage := range p.Stages {
		if !advancedIDPattern.MatchString(stage.ID) || len(stage.ID) > 24 || strings.TrimSpace(stage.Name) == "" || len(stage.Name) > 100 || stage.Order < 1 || stage.Order > 100 || orders[stage.Order] {
			return errors.New("invalid or duplicate pipeline stage")
		}
		if _, exists := stages[stage.ID]; exists {
			return errors.New("duplicate stage ID")
		}
		orders[stage.Order] = true
		for _, field := range stage.RequiredFields {
			if !advancedIDPattern.MatchString(strings.ToLower(field)) || len(field) > 64 {
				return errors.New("invalid required field name")
			}
		}
		stages[stage.ID] = stage
	}
	for _, stage := range p.Stages {
		for _, target := range stage.AllowedTransitions {
			if target == stage.ID || stages[target].ID == "" {
				return errors.New("invalid stage transition")
			}
		}
	}
	return nil
}

func normalizeFieldName(name string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(name)), "_", "")
}

// CanTransition validates a custom pipeline transition and required fields.
// Existing CRM stage values remain untouched; this validates rows whose stage
// matches one of the custom stage IDs.
func (p PipelineDefinition) CanTransition(from, to string, values map[string]any) error {
	if err := p.Validate(); err != nil {
		return err
	}
	var source, target *PipelineStage
	for i := range p.Stages {
		if p.Stages[i].ID == from {
			source = &p.Stages[i]
		}
		if p.Stages[i].ID == to {
			target = &p.Stages[i]
		}
	}
	if source == nil || target == nil {
		return errors.New("unknown pipeline stage")
	}
	allowed := false
	for _, next := range source.AllowedTransitions {
		if next == to {
			allowed = true
			break
		}
	}
	if !allowed {
		return errors.New("pipeline transition not allowed")
	}
	normalized := map[string]any{}
	for key, value := range values {
		normalized[normalizeFieldName(key)] = value
	}
	for _, required := range target.RequiredFields {
		value, exists := normalized[normalizeFieldName(required)]
		if !exists || value == nil || value == "" {
			return errors.New("required field missing for stage " + to)
		}
	}
	return nil
}

func (p PipelineDefinition) SortedStages() []PipelineStage {
	out := append([]PipelineStage(nil), p.Stages...)
	sort.Slice(out, func(i, j int) bool { return out[i].Order < out[j].Order })
	return out
}
