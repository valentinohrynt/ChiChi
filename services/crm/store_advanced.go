package crm

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"app/services/integrations"

	"go.laravel.com/cache"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
)

func normalizeWorkspace(workspace string) (string, error) {
	workspace = strings.TrimSpace(workspace)
	if workspace == "" {
		workspace = "default"
	}
	if len(workspace) > 64 {
		return "", errors.New("invalid workspace")
	}
	return workspace, nil
}

type fieldDefinitionRow struct {
	ID        string `db:"id"`
	Workspace string `db:"workspace"`
	Name      string `db:"name"`
	FieldType string `db:"field_type"`
	Options   string `db:"options"`
	Required  bool   `db:"required"`
	Revision  string `db:"revision"`
}

func ListFieldDefinitions(ctx context.Context, workspace string) ([]FieldDefinition, error) {
	workspace, err := normalizeWorkspace(workspace)
	if err != nil {
		return nil, err
	}
	rows, err := db.Select[fieldDefinitionRow](ctx, "select id,workspace,name,field_type,options,required,revision from chichi_crm_field_definitions where workspace=? order by id limit 100", workspace)
	if err != nil {
		return nil, err
	}
	out := make([]FieldDefinition, 0, len(rows))
	for _, row := range rows {
		def := FieldDefinition{ID: row.ID, Workspace: row.Workspace, Name: row.Name, Type: FieldType(row.FieldType), Required: row.Required, Revision: row.Revision}
		if row.Options != "" {
			if err := json.Unmarshal([]byte(row.Options), &def.Options); err != nil {
				return nil, errors.New("CRM field options corrupted")
			}
		}
		out = append(out, def)
	}
	return out, nil
}

func getFieldDefinition(ctx context.Context, workspace, id string) (FieldDefinition, error) {
	rows, err := db.Select[fieldDefinitionRow](ctx, "select id,workspace,name,field_type,options,required,revision from chichi_crm_field_definitions where workspace=? and id=?", workspace, id)
	if err != nil {
		return FieldDefinition{}, err
	}
	if len(rows) != 1 {
		return FieldDefinition{}, errors.New("CRM field not found")
	}
	row := rows[0]
	def := FieldDefinition{ID: row.ID, Workspace: row.Workspace, Name: row.Name, Type: FieldType(row.FieldType), Required: row.Required, Revision: row.Revision}
	if row.Options != "" {
		if err := json.Unmarshal([]byte(row.Options), &def.Options); err != nil {
			return FieldDefinition{}, errors.New("CRM field options corrupted")
		}
	}
	return def, nil
}

func SaveFieldDefinition(ctx context.Context, def FieldDefinition, expectedRevision string) (string, error) {
	workspace, err := normalizeWorkspace(def.Workspace)
	if err != nil {
		return "", err
	}
	def.Workspace = workspace
	if err := def.Validate(); err != nil {
		return "", err
	}
	options, err := json.Marshal(def.Options)
	if err != nil {
		return "", err
	}
	var savedRevision string
	acquired, err := cache.Lock("chichi:crm:fields:"+workspace, 20*time.Second).Run(ctx, func(ctx context.Context) error {
		rows, err := db.Select[fieldDefinitionRow](ctx, "select id,workspace,name,field_type,options,required,revision from chichi_crm_field_definitions where workspace=? and id=?", workspace, def.ID)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			if expectedRevision != "" {
				return errors.New("stale CRM field revision")
			}
			count, err := db.SelectOne[int64](ctx, "select count(*) from chichi_crm_field_definitions where workspace=?", workspace)
			if err != nil {
				return err
			}
			if count >= 100 {
				return errors.New("CRM custom field limit reached")
			}
		} else if rows[0].Revision != expectedRevision {
			return errors.New("stale CRM field revision")
		}
		next, err := integrations.NewID()
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		if len(rows) == 0 {
			_, err = db.Exec(ctx, "insert into chichi_crm_field_definitions (id,workspace,name,field_type,options,required,revision,created_at,updated_at) values (?,?,?,?,?,?,?,?,?)",
				def.ID, workspace, def.Name, string(def.Type), string(options), def.Required, next, now, now)
		} else {
			_, err = db.Exec(ctx, "update chichi_crm_field_definitions set name=?,field_type=?,options=?,required=?,revision=?,updated_at=? where workspace=? and id=? and revision=?",
				def.Name, string(def.Type), string(options), def.Required, next, now, workspace, def.ID, expectedRevision)
		}
		if err != nil {
			return err
		}
		savedRevision = next
		return nil
	})
	if err != nil {
		return "", err
	}
	if !acquired {
		return "", errors.New("CRM fields busy")
	}
	return savedRevision, nil
}

type fieldValueRow struct {
	Scope      string    `db:"scope"`
	Ciphertext string    `db:"ciphertext"`
	Revision   string    `db:"revision"`
	UpdatedAt  time.Time `db:"updated_at"`
}

func SetFieldValue(ctx context.Context, workspace, scope, fieldID string, value any, expectedRevision string) (string, error) {
	workspace, err := normalizeWorkspace(workspace)
	if err != nil {
		return "", err
	}
	if !ValidScope(scope) || !advancedIDPattern.MatchString(fieldID) {
		return "", errors.New("invalid contact or field ID")
	}
	var savedRevision string
	acquired, err := cache.Lock("chichi:crm:fields:"+workspace+":"+scope, 20*time.Second).Run(ctx, func(ctx context.Context) error {
		def, err := getFieldDefinition(ctx, workspace, fieldID)
		if err != nil {
			return err
		}
		if err := ValidateFieldValue(def, value); err != nil {
			return err
		}
		rows, err := db.Select[fieldValueRow](ctx, "select scope,ciphertext,revision,updated_at from chichi_crm_field_values where workspace=? and scope=? and field_id=?", workspace, scope, fieldID)
		if err != nil {
			return err
		}
		if expectedRevision != "" && (len(rows) != 1 || rows[0].Revision != expectedRevision) {
			return errors.New("stale CRM field value revision")
		}
		if len(rows) == 0 && expectedRevision != "" {
			return errors.New("CRM field value missing")
		}
		raw, err := json.Marshal(map[string]any{"value": value})
		if err != nil {
			return err
		}
		sealed, err := crypt.EncryptString(ctx, string(raw))
		if err != nil {
			return err
		}
		next, err := integrations.NewID()
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		return db.Transaction(ctx, func(ctx context.Context) error {
			if _, err := db.Exec(ctx, "delete from chichi_crm_field_values where workspace=? and scope=? and field_id=?", workspace, scope, fieldID); err != nil {
				return err
			}
			_, err := db.Exec(ctx, "insert into chichi_crm_field_values (workspace,scope,field_id,ciphertext,revision,updated_at) values (?,?,?,?,?,?)", workspace, scope, fieldID, sealed, next, now)
			if err != nil {
				return err
			}
			savedRevision = next
			return nil
		})
	})
	if err != nil {
		return "", err
	}
	if !acquired {
		return "", errors.New("CRM field values busy")
	}
	return savedRevision, nil
}

type fieldValueJoinRow struct {
	FieldID    string    `db:"field_id"`
	Ciphertext string    `db:"ciphertext"`
	Revision   string    `db:"revision"`
	UpdatedAt  time.Time `db:"updated_at"`
}

func GetFieldValues(ctx context.Context, workspace, scope string) ([]FieldValue, error) {
	workspace, err := normalizeWorkspace(workspace)
	if err != nil {
		return nil, err
	}
	if !ValidScope(scope) {
		return nil, errors.New("invalid contact")
	}
	rows, err := db.Select[fieldValueJoinRow](ctx, "select field_id,ciphertext,revision,updated_at from chichi_crm_field_values where workspace=? and scope=? order by field_id limit 100", workspace, scope)
	if err != nil {
		return nil, err
	}
	out := make([]FieldValue, 0, len(rows))
	for _, row := range rows {
		raw, err := crypt.DecryptString(ctx, row.Ciphertext)
		if err != nil {
			return nil, err
		}
		var wrapper struct {
			Value any `json:"value"`
		}
		if err := json.Unmarshal([]byte(raw), &wrapper); err != nil {
			return nil, errors.New("CRM field value corrupted")
		}
		out = append(out, FieldValue{Workspace: workspace, Scope: scope, FieldID: row.FieldID, Value: wrapper.Value, Revision: row.Revision, UpdatedAt: row.UpdatedAt})
	}
	return out, nil
}

type scoringRuleRow struct {
	Ciphertext string `db:"ciphertext"`
	Enabled    bool   `db:"enabled"`
	Revision   string `db:"revision"`
}

func ListScoringRules(ctx context.Context, workspace string) ([]ScoringRule, error) {
	workspace, err := normalizeWorkspace(workspace)
	if err != nil {
		return nil, err
	}
	rows, err := db.Select[scoringRuleRow](ctx, "select ciphertext,enabled,revision from chichi_crm_scoring_rules where workspace=? order by id limit 100", workspace)
	if err != nil {
		return nil, err
	}
	out := make([]ScoringRule, 0, len(rows))
	for _, row := range rows {
		raw, err := crypt.DecryptString(ctx, row.Ciphertext)
		if err != nil {
			return nil, err
		}
		var rule ScoringRule
		if err := json.Unmarshal([]byte(raw), &rule); err != nil {
			return nil, errors.New("scoring rule corrupted")
		}
		rule.Workspace, rule.Enabled, rule.Revision = workspace, row.Enabled, row.Revision
		out = append(out, rule)
	}
	return out, nil
}

func SaveScoringRule(ctx context.Context, rule ScoringRule, expectedRevision string) (string, error) {
	workspace, err := normalizeWorkspace(rule.Workspace)
	if err != nil {
		return "", err
	}
	rule.Workspace = workspace
	if err := rule.Validate(); err != nil {
		return "", err
	}
	var saved string
	acquired, err := cache.Lock("chichi:crm:scoring:"+workspace, 20*time.Second).Run(ctx, func(ctx context.Context) error {
		rows, err := db.Select[scoringRuleRow](ctx, "select ciphertext,enabled,revision from chichi_crm_scoring_rules where workspace=? and id=?", workspace, rule.ID)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			if expectedRevision != "" {
				return errors.New("stale scoring rule revision")
			}
			count, err := db.SelectOne[int64](ctx, "select count(*) from chichi_crm_scoring_rules where workspace=?", workspace)
			if err != nil {
				return err
			}
			if count >= 100 {
				return errors.New("scoring rule limit reached")
			}
		} else if rows[0].Revision != expectedRevision {
			return errors.New("stale scoring rule revision")
		}
		raw, err := json.Marshal(rule)
		if err != nil {
			return err
		}
		sealed, err := crypt.EncryptString(ctx, string(raw))
		if err != nil {
			return err
		}
		next, err := integrations.NewID()
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		if len(rows) == 0 {
			_, err = db.Exec(ctx, "insert into chichi_crm_scoring_rules (id,workspace,ciphertext,enabled,revision,created_at,updated_at) values (?,?,?,?,?,?,?)", rule.ID, workspace, sealed, rule.Enabled, next, now, now)
		} else {
			_, err = db.Exec(ctx, "update chichi_crm_scoring_rules set ciphertext=?,enabled=?,revision=?,updated_at=? where workspace=? and id=? and revision=?", sealed, rule.Enabled, next, now, workspace, rule.ID, expectedRevision)
		}
		if err != nil {
			return err
		}
		saved = next
		return nil
	})
	if err != nil {
		return "", err
	}
	if !acquired {
		return "", errors.New("scoring rules busy")
	}
	return saved, nil
}

func SaveLeadScore(ctx context.Context, record LeadScoreRecord) error {
	workspace, err := normalizeWorkspace(record.Workspace)
	if err != nil {
		return err
	}
	if !ValidScope(record.Scope) || record.Score < 0 || record.Score > 100 {
		return errors.New("invalid lead score")
	}
	switch record.Source {
	case "rules", "ai", "manual":
	default:
		return errors.New("invalid lead score source")
	}
	if record.Source == "manual" && (strings.TrimSpace(record.Actor) == "" || len(record.Actor) > 64 || len(strings.TrimSpace(record.Reason)) < 5 || len(record.Reason) > 500) {
		return errors.New("manual lead score override requires actor and reason")
	}
	if len(record.Contributions) > 100 {
		return errors.New("too many score contributions")
	}
	raw, err := json.Marshal(record)
	if err != nil {
		return err
	}
	sealed, err := crypt.EncryptString(ctx, string(raw))
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if record.CreatedAt.IsZero() {
		record.CreatedAt = now
	}
	var actor any
	if record.Actor != "" {
		actor = record.Actor
	}
	_, err = db.Exec(ctx, "insert into chichi_lead_scores (workspace,scope,score,source,ciphertext,actor,created_at) values (?,?,?,?,?,?,?)", workspace, record.Scope, record.Score, record.Source, sealed, actor, record.CreatedAt)
	return err
}

type leadScoreRow struct {
	ID         int64     `db:"id"`
	Workspace  string    `db:"workspace"`
	Scope      string    `db:"scope"`
	Score      int       `db:"score"`
	Source     string    `db:"source"`
	Ciphertext string    `db:"ciphertext"`
	Actor      *string   `db:"actor"`
	CreatedAt  time.Time `db:"created_at"`
}

func LeadScoreHistory(ctx context.Context, workspace, scope string) ([]LeadScoreRecord, error) {
	workspace, err := normalizeWorkspace(workspace)
	if err != nil {
		return nil, err
	}
	if !ValidScope(scope) {
		return nil, errors.New("invalid contact")
	}
	rows, err := db.Select[leadScoreRow](ctx, "select id,workspace,scope,score,source,ciphertext,actor,created_at from chichi_lead_scores where workspace=? and scope=? order by created_at desc,id desc limit 100", workspace, scope)
	if err != nil {
		return nil, err
	}
	out := make([]LeadScoreRecord, 0, len(rows))
	for _, row := range rows {
		raw, err := crypt.DecryptString(ctx, row.Ciphertext)
		if err != nil {
			return nil, err
		}
		var record LeadScoreRecord
		if err := json.Unmarshal([]byte(raw), &record); err != nil {
			return nil, errors.New("lead score record corrupted")
		}
		record.ID, record.Workspace, record.Scope, record.Score, record.Source, record.CreatedAt = row.ID, row.Workspace, row.Scope, row.Score, row.Source, row.CreatedAt
		if row.Actor != nil {
			record.Actor = *row.Actor
		}
		out = append(out, record)
	}
	return out, nil
}

func LatestLeadScore(ctx context.Context, workspace, scope string) (*LeadScoreRecord, error) {
	history, err := LeadScoreHistory(ctx, workspace, scope)
	if err != nil {
		return nil, err
	}
	if len(history) == 0 {
		return nil, nil
	}
	return &history[0], nil
}

func OverrideLeadScore(ctx context.Context, workspace, scope string, score int, actor, reason string) error {
	return SaveLeadScore(ctx, LeadScoreRecord{Workspace: workspace, Scope: scope, Score: score, Source: "manual", Actor: actor, Reason: strings.TrimSpace(reason)})
}

type segmentRow struct {
	ID         string `db:"id"`
	Ciphertext string `db:"ciphertext"`
	Revision   string `db:"revision"`
}

func SaveSegment(ctx context.Context, segment Segment, expectedRevision string) (string, error) {
	workspace, err := normalizeWorkspace(segment.Workspace)
	if err != nil {
		return "", err
	}
	segment.Workspace = workspace
	if err := segment.Validate(); err != nil {
		return "", err
	}
	var saved string
	acquired, err := cache.Lock("chichi:crm:segments:"+workspace, 20*time.Second).Run(ctx, func(ctx context.Context) error {
		rows, err := db.Select[segmentRow](ctx, "select id,ciphertext,revision from chichi_crm_segments where workspace=? and id=?", workspace, segment.ID)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			if expectedRevision != "" {
				return errors.New("stale segment revision")
			}
			count, err := db.SelectOne[int64](ctx, "select count(*) from chichi_crm_segments where workspace=?", workspace)
			if err != nil {
				return err
			}
			if count >= 100 {
				return errors.New("segment limit reached")
			}
		} else if rows[0].Revision != expectedRevision {
			return errors.New("stale segment revision")
		}
		raw, err := json.Marshal(segment)
		if err != nil {
			return err
		}
		sealed, err := crypt.EncryptString(ctx, string(raw))
		if err != nil {
			return err
		}
		next, err := integrations.NewID()
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		if len(rows) == 0 {
			_, err = db.Exec(ctx, "insert into chichi_crm_segments (id,workspace,name,ciphertext,revision,created_at,updated_at) values (?,?,?,?,?,?,?)", segment.ID, workspace, segment.Name, sealed, next, now, now)
		} else {
			_, err = db.Exec(ctx, "update chichi_crm_segments set name=?,ciphertext=?,revision=?,updated_at=? where workspace=? and id=? and revision=?", segment.Name, sealed, next, now, workspace, segment.ID, expectedRevision)
		}
		if err != nil {
			return err
		}
		saved = next
		return nil
	})
	if err != nil {
		return "", err
	}
	if !acquired {
		return "", errors.New("segments busy")
	}
	return saved, nil
}

func ListSegments(ctx context.Context, workspace string) ([]Segment, error) {
	workspace, err := normalizeWorkspace(workspace)
	if err != nil {
		return nil, err
	}
	rows, err := db.Select[segmentRow](ctx, "select id,ciphertext,revision from chichi_crm_segments where workspace=? order by name,id limit 100", workspace)
	if err != nil {
		return nil, err
	}
	out := make([]Segment, 0, len(rows))
	for _, row := range rows {
		raw, err := crypt.DecryptString(ctx, row.Ciphertext)
		if err != nil {
			return nil, err
		}
		var segment Segment
		if err := json.Unmarshal([]byte(raw), &segment); err != nil {
			return nil, errors.New("segment corrupted")
		}
		segment.ID, segment.Workspace, segment.Revision = row.ID, workspace, row.Revision
		out = append(out, segment)
	}
	return out, nil
}

type pipelineRow struct {
	ID         string `db:"id"`
	Ciphertext string `db:"ciphertext"`
	Revision   string `db:"revision"`
}

func SavePipeline(ctx context.Context, pipeline PipelineDefinition, expectedRevision string) (string, error) {
	workspace, err := normalizeWorkspace(pipeline.Workspace)
	if err != nil {
		return "", err
	}
	pipeline.Workspace = workspace
	if err := pipeline.Validate(); err != nil {
		return "", err
	}
	var saved string
	acquired, err := cache.Lock("chichi:crm:pipelines:"+workspace, 20*time.Second).Run(ctx, func(ctx context.Context) error {
		rows, err := db.Select[pipelineRow](ctx, "select id,ciphertext,revision from chichi_crm_pipelines where workspace=? and id=?", workspace, pipeline.ID)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			if expectedRevision != "" {
				return errors.New("stale pipeline revision")
			}
			count, err := db.SelectOne[int64](ctx, "select count(*) from chichi_crm_pipelines where workspace=?", workspace)
			if err != nil {
				return err
			}
			if count >= 32 {
				return errors.New("pipeline limit reached")
			}
		} else if rows[0].Revision != expectedRevision {
			return errors.New("stale pipeline revision")
		}
		raw, err := json.Marshal(pipeline)
		if err != nil {
			return err
		}
		sealed, err := crypt.EncryptString(ctx, string(raw))
		if err != nil {
			return err
		}
		next, err := integrations.NewID()
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		if len(rows) == 0 {
			_, err = db.Exec(ctx, "insert into chichi_crm_pipelines (id,workspace,name,ciphertext,revision,created_at,updated_at) values (?,?,?,?,?,?,?)", pipeline.ID, workspace, pipeline.Name, sealed, next, now, now)
		} else {
			_, err = db.Exec(ctx, "update chichi_crm_pipelines set name=?,ciphertext=?,revision=?,updated_at=? where workspace=? and id=? and revision=?", pipeline.Name, sealed, next, now, workspace, pipeline.ID, expectedRevision)
		}
		if err != nil {
			return err
		}
		saved = next
		return nil
	})
	if err != nil {
		return "", err
	}
	if !acquired {
		return "", errors.New("pipelines busy")
	}
	return saved, nil
}

func GetPipeline(ctx context.Context, workspace, id string) (PipelineDefinition, error) {
	workspace, err := normalizeWorkspace(workspace)
	if err != nil {
		return PipelineDefinition{}, err
	}
	rows, err := db.Select[pipelineRow](ctx, "select id,ciphertext,revision from chichi_crm_pipelines where workspace=? and id=?", workspace, id)
	if err != nil {
		return PipelineDefinition{}, err
	}
	if len(rows) != 1 {
		return PipelineDefinition{}, errors.New("pipeline not found")
	}
	raw, err := crypt.DecryptString(ctx, rows[0].Ciphertext)
	if err != nil {
		return PipelineDefinition{}, err
	}
	var pipeline PipelineDefinition
	if err := json.Unmarshal([]byte(raw), &pipeline); err != nil {
		return PipelineDefinition{}, errors.New("pipeline corrupted")
	}
	pipeline.ID, pipeline.Workspace, pipeline.Revision = rows[0].ID, workspace, rows[0].Revision
	return pipeline, nil
}
