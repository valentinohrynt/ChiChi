package workflow

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
)

// DBStore encrypts run, checkpoint, event and approval payloads with APP_KEY
// and persists them through the existing Laravel Go database abstraction.
type DBStore struct{}

func NewDBStore() *DBStore { return &DBStore{} }

var _ Store = (*DBStore)(nil)

type runRow struct {
	Ciphertext string `db:"ciphertext"`
}

func (s *DBStore) SaveRun(ctx context.Context, run *Run) error {
	if run == nil || run.ID == "" || run.Status == "" {
		return errors.New("invalid workflow run")
	}
	raw, err := json.Marshal(run)
	if err != nil {
		return err
	}
	if len(raw) > 2*1024*1024 {
		return errors.New("workflow run state too large")
	}
	sealed, err := crypt.EncryptString(ctx, string(raw))
	if err != nil {
		return err
	}
	acquired, err := cache.Lock("chichi:workflow:run:"+run.ID, 20*time.Second).Run(ctx, func(ctx context.Context) error {
		existing, err := db.SelectOne[int64](ctx, "select count(*) from chichi_workflow_runs where id=?", run.ID)
		if err != nil {
			return err
		}
		workspace := run.Workspace
		if workspace == "" {
			workspace = "default"
		}
		created := run.StartedAt
		if created.IsZero() {
			created = time.Now().UTC()
		}
		updated := run.UpdatedAt
		if updated.IsZero() {
			updated = time.Now().UTC()
		}
		var idem any
		if run.IdempotencyKey != "" {
			idem = run.IdempotencyKey
		}
		if existing == 0 {
			_, err = db.Exec(ctx, "insert into chichi_workflow_runs (id,workspace,workflow_id,workflow_version,status,ciphertext,idempotency_key,created_at,updated_at) values (?,?,?,?,?,?,?,?,?)",
				run.ID, workspace, run.WorkflowID, run.WorkflowVersion, string(run.Status), sealed, idem, created, updated)
			return err
		}
		_, err = db.Exec(ctx, "update chichi_workflow_runs set workspace=?,workflow_id=?,workflow_version=?,status=?,ciphertext=?,idempotency_key=?,updated_at=? where id=?",
			workspace, run.WorkflowID, run.WorkflowVersion, string(run.Status), sealed, idem, updated, run.ID)
		return err
	})
	if err != nil {
		return err
	}
	if !acquired {
		return errors.New("workflow run busy")
	}
	return nil
}

func decodeRun(ctx context.Context, sealed string) (*Run, error) {
	raw, err := crypt.DecryptString(ctx, sealed)
	if err != nil {
		return nil, err
	}
	var run Run
	if err := json.Unmarshal([]byte(raw), &run); err != nil {
		return nil, errors.New("workflow run state corrupt")
	}
	if run.State.NodeState == nil {
		run.State.NodeState = map[string]string{}
	}
	if run.State.EdgeState == nil {
		run.State.EdgeState = map[string]string{}
	}
	if run.State.NodeOutputs == nil {
		run.State.NodeOutputs = map[string]map[string]any{}
	}
	if run.State.Variables == nil {
		run.State.Variables = map[string]any{}
	}
	return &run, nil
}

func (s *DBStore) GetRun(ctx context.Context, id string) (*Run, error) {
	if len(id) == 0 || len(id) > 128 {
		return nil, errors.New("invalid run ID")
	}
	row, err := db.SelectOne[runRow](ctx, "select ciphertext from chichi_workflow_runs where id=?", id)
	if err != nil {
		return nil, err
	}
	return decodeRun(ctx, row.Ciphertext)
}

func (s *DBStore) FindRunByIdempotency(ctx context.Context, workspace, key string) (*Run, error) {
	if workspace == "" {
		workspace = "default"
	}
	if key == "" || len(key) > 128 {
		return nil, errors.New("invalid idempotency key")
	}
	row, err := db.SelectOne[runRow](ctx, "select ciphertext from chichi_workflow_runs where workspace=? and idempotency_key=? order by created_at asc limit 1", workspace, key)
	if err != nil {
		return nil, err
	}
	return decodeRun(ctx, row.Ciphertext)
}

func (s *DBStore) AppendEvent(ctx context.Context, event Event) error {
	if event.RunID == "" || event.Kind == "" || len(event.Kind) > 64 {
		return errors.New("invalid workflow event")
	}
	data := event.Data
	if data == nil {
		data = map[string]any{}
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	if len(raw) > 256*1024 {
		return errors.New("workflow event too large")
	}
	sealed, err := crypt.EncryptString(ctx, string(raw))
	if err != nil {
		return err
	}
	created := event.CreatedAt
	if created.IsZero() {
		created = time.Now().UTC()
	}
	var node any
	if event.NodeID != "" {
		node = event.NodeID
	}
	_, err = db.Exec(ctx, "insert into chichi_workflow_events (run_id,node_id,kind,ciphertext,created_at) values (?,?,?,?,?)", event.RunID, node, event.Kind, sealed, created)
	return err
}

type eventRow struct {
	ID         int64     `db:"id"`
	RunID      string    `db:"run_id"`
	NodeID     *string   `db:"node_id"`
	Kind       string    `db:"kind"`
	Ciphertext string    `db:"ciphertext"`
	CreatedAt  time.Time `db:"created_at"`
}

func (s *DBStore) ListEvents(ctx context.Context, runID string) ([]Event, error) {
	rows, err := db.Select[eventRow](ctx, "select id,run_id,node_id,kind,ciphertext,created_at from chichi_workflow_events where run_id=? order by id asc limit 2000", runID)
	if err != nil {
		return nil, err
	}
	out := make([]Event, 0, len(rows))
	for _, row := range rows {
		event := Event{ID: row.ID, RunID: row.RunID, Kind: row.Kind, CreatedAt: row.CreatedAt}
		if row.NodeID != nil {
			event.NodeID = *row.NodeID
		}
		raw, err := crypt.DecryptString(ctx, row.Ciphertext)
		if err != nil {
			return nil, err
		}
		if raw != "" && raw != "null" {
			if err := json.Unmarshal([]byte(raw), &event.Data); err != nil {
				return nil, errors.New("workflow event data corrupt")
			}
		}
		out = append(out, event)
	}
	return out, nil
}

func (s *DBStore) SaveCheckpoint(ctx context.Context, checkpoint Checkpoint) error {
	if checkpoint.RunID == "" || checkpoint.Sequence < 0 {
		return errors.New("invalid checkpoint")
	}
	raw, err := json.Marshal(checkpoint)
	if err != nil {
		return err
	}
	if len(raw) > 2*1024*1024 {
		return errors.New("checkpoint too large")
	}
	sealed, err := crypt.EncryptString(ctx, string(raw))
	if err != nil {
		return err
	}
	created := checkpoint.CreatedAt
	if created.IsZero() {
		created = time.Now().UTC()
	}
	var node any
	if checkpoint.NodeID != "" {
		node = checkpoint.NodeID
	}
	_, err = db.Exec(ctx, "insert into chichi_workflow_checkpoints (run_id,sequence,node_id,ciphertext,created_at) values (?,?,?,?,?)", checkpoint.RunID, checkpoint.Sequence, node, sealed, created)
	return err
}

type checkpointRow struct {
	Ciphertext string `db:"ciphertext"`
}

func (s *DBStore) LatestCheckpoint(ctx context.Context, runID string) (Checkpoint, error) {
	row, err := db.SelectOne[checkpointRow](ctx, "select ciphertext from chichi_workflow_checkpoints where run_id=? order by sequence desc limit 1", runID)
	if err != nil {
		return Checkpoint{}, err
	}
	raw, err := crypt.DecryptString(ctx, row.Ciphertext)
	if err != nil {
		return Checkpoint{}, err
	}
	var checkpoint Checkpoint
	if err := json.Unmarshal([]byte(raw), &checkpoint); err != nil {
		return Checkpoint{}, errors.New("checkpoint corrupted")
	}
	return checkpoint, nil
}

func (s *DBStore) CreateApproval(ctx context.Context, approval Approval) error {
	if approval.ID == "" || approval.RunID == "" || approval.NodeID == "" || approval.Status == "" {
		return errors.New("invalid approval")
	}
	request := approval.Request
	if request == nil {
		request = map[string]any{}
	}
	raw, err := json.Marshal(request)
	if err != nil || len(raw) > 128*1024 {
		return errors.New("approval request invalid or too large")
	}
	sealed, err := crypt.EncryptString(ctx, string(raw))
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, "insert into chichi_workflow_approvals (id,run_id,node_id,status,ciphertext,expires_at,created_at,updated_at) values (?,?,?,?,?,?,?,?)",
		approval.ID, approval.RunID, approval.NodeID, approval.Status, sealed, approval.ExpiresAt, approval.CreatedAt, approval.UpdatedAt)
	return err
}

type approvalRow struct {
	ID         string    `db:"id"`
	RunID      string    `db:"run_id"`
	NodeID     string    `db:"node_id"`
	Status     string    `db:"status"`
	Ciphertext string    `db:"ciphertext"`
	Decision   *string   `db:"decision"`
	DecidedBy  *string   `db:"decided_by"`
	ExpiresAt  time.Time `db:"expires_at"`
	CreatedAt  time.Time `db:"created_at"`
	UpdatedAt  time.Time `db:"updated_at"`
}

func (s *DBStore) GetApproval(ctx context.Context, id string) (Approval, error) {
	row, err := db.SelectOne[approvalRow](ctx, "select id,run_id,node_id,status,ciphertext,decision,decided_by,expires_at,created_at,updated_at from chichi_workflow_approvals where id=?", id)
	if err != nil {
		return Approval{}, err
	}
	approval := Approval{ID: row.ID, RunID: row.RunID, NodeID: row.NodeID, Status: row.Status, ExpiresAt: row.ExpiresAt, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt}
	if row.Decision != nil {
		approval.Decision = *row.Decision
	}
	if row.DecidedBy != nil {
		approval.DecidedBy = *row.DecidedBy
	}
	raw, err := crypt.DecryptString(ctx, row.Ciphertext)
	if err != nil {
		return Approval{}, err
	}
	if raw != "" && raw != "null" {
		if err := json.Unmarshal([]byte(raw), &approval.Request); err != nil {
			return Approval{}, errors.New("approval request corrupt")
		}
	}
	return approval, nil
}

func (s *DBStore) ResolveApproval(ctx context.Context, id, decision, by string, at time.Time) error {
	if decision != "approved" && decision != "rejected" {
		return errors.New("invalid approval decision")
	}
	if strings.TrimSpace(by) == "" || len(by) > 64 {
		return errors.New("approval actor required")
	}
	res, err := db.Exec(ctx, "update chichi_workflow_approvals set status=?,decision=?,decided_by=?,updated_at=? where id=? and status=? and expires_at>?",
		decision, decision, by, at, id, "pending", at)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil || n != 1 {
		return errors.New("approval expired, resolved or not found")
	}
	return nil
}

type versionRow struct {
	ID            int64     `db:"id"`
	WorkflowID    string    `db:"workflow_id"`
	Version       int       `db:"version"`
	SchemaVersion string    `db:"schema_version"`
	Ciphertext    string    `db:"ciphertext"`
	Author        *string   `db:"author"`
	Changelog     *string   `db:"changelog"`
	CreatedAt     time.Time `db:"created_at"`
}

// VersionSummary is immutable version history metadata.
type VersionSummary struct {
	Version   int       `json:"version"`
	Author    string    `json:"author,omitempty"`
	Changelog string    `json:"changelog,omitempty"`
	Checksum  string    `json:"checksum"`
	CreatedAt time.Time `json:"created_at"`
}

// WorkflowSummary lists a workflow and its latest/active versions.
type WorkflowSummary struct {
	ID            string    `json:"id"`
	Workspace     string    `json:"workspace"`
	Name          string    `json:"name"`
	LatestVersion int       `json:"latest_version"`
	ActiveVersion int       `json:"active_version"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type RunSummary struct {
	ID              string    `json:"id"`
	Workspace       string    `json:"workspace"`
	WorkflowID      string    `json:"workflow_id"`
	WorkflowVersion int       `json:"workflow_version"`
	Status          Status    `json:"status"`
	WaitingNode     string    `json:"waiting_node,omitempty"`
	ApprovalID      string    `json:"approval_id,omitempty"`
	UpdatedAt       time.Time `json:"updated_at"`
}

func (s *DBStore) RecentRuns(ctx context.Context, workspace string, limit int) ([]RunSummary, error) {
	if workspace == "" {
		workspace = "default"
	}
	if limit < 1 || limit > 100 {
		limit = 25
	}
	rows, err := db.Select[struct {
		ID         string    `db:"id"`
		Workspace  string    `db:"workspace"`
		WorkflowID string    `db:"workflow_id"`
		Version    int       `db:"workflow_version"`
		Status     string    `db:"status"`
		Ciphertext string    `db:"ciphertext"`
		UpdatedAt  time.Time `db:"updated_at"`
	}](ctx, "select id,workspace,workflow_id,workflow_version,status,ciphertext,updated_at from chichi_workflow_runs where workspace=? order by updated_at desc limit ?", workspace, limit)
	if err != nil {
		return nil, err
	}
	out := make([]RunSummary, 0, len(rows))
	for _, row := range rows {
		run, err := decodeRun(ctx, row.Ciphertext)
		if err != nil {
			return nil, err
		}
		out = append(out, RunSummary{ID: row.ID, Workspace: row.Workspace, WorkflowID: row.WorkflowID, WorkflowVersion: row.Version, Status: Status(row.Status), WaitingNode: run.WaitingNode, ApprovalID: run.ApprovalID, UpdatedAt: row.UpdatedAt})
	}
	return out, nil
}

type DBDefinitionStore struct{}

func NewDBDefinitionStore() *DBDefinitionStore { return &DBDefinitionStore{} }

var _ DefinitionProvider = (*DBDefinitionStore)(nil)

// Publish creates an immutable new version and makes it active.
func (s *DBDefinitionStore) Publish(ctx context.Context, def Definition, author, changelog string) (int, error) {
	return s.PublishExpected(ctx, def, author, changelog, -1)
}

// PublishExpected publishes only if the current latest version matches
// expectedLatest. Pass -1 to skip optimistic concurrency checking.
func (s *DBDefinitionStore) PublishExpected(ctx context.Context, def Definition, author, changelog string, expectedLatest int) (int, error) {
	if len(author) > 64 || len(changelog) > 500 {
		return 0, errors.New("publish metadata too large")
	}
	def.Version = 0
	if err := ValidateDefinition(def, BuiltinRegistry()); err != nil {
		return 0, err
	}
	workspace := def.Workspace
	if workspace == "" {
		workspace = "default"
	}
	var published int
	acquired, err := cache.Lock("chichi:workflow:definition:"+def.ID, 20*time.Second).Run(ctx, func(ctx context.Context) error {
		type workflowRow struct {
			ID            string `db:"id"`
			Workspace     string `db:"workspace"`
			LatestVersion int    `db:"latest_version"`
		}
		rows, err := db.Select[workflowRow](ctx, "select id,workspace,latest_version from chichi_workflows where id=?", def.ID)
		if err != nil {
			return err
		}
		latest := 0
		if len(rows) == 1 {
			latest = rows[0].LatestVersion
			if rows[0].Workspace != workspace {
				return errors.New("workflow belongs to another workspace")
			}
			if expectedLatest >= 0 && latest != expectedLatest {
				return errors.New("workflow published version changed")
			}
		} else {
			if expectedLatest > 0 {
				return errors.New("workflow published version changed")
			}
			now := time.Now().UTC()
			_, err = db.Exec(ctx, "insert into chichi_workflows (id,workspace,name,latest_version,active_version,created_at,updated_at) values (?,?,?,?,?,?,?)", def.ID, workspace, def.Name, 0, 0, now, now)
			if err != nil {
				return err
			}
		}
		next := latest + 1
		def.Version = next
		raw, err := json.Marshal(def)
		if err != nil {
			return err
		}
		sealed, err := crypt.EncryptString(ctx, string(raw))
		if err != nil {
			return err
		}
		sum := sha256.Sum256(raw)
		checksum := hex.EncodeToString(sum[:])
		now := time.Now().UTC()
		var authorValue, changelogValue any
		if author != "" {
			authorValue = author
		}
		if changelog != "" {
			changelogValue = changelog
		}
		return db.Transaction(ctx, func(ctx context.Context) error {
			if _, err := db.Exec(ctx, "insert into chichi_workflow_versions (workflow_id,version,schema_version,ciphertext,checksum,author,changelog,created_at) values (?,?,?,?,?,?,?,?)",
				def.ID, next, def.SchemaVersion, sealed, checksum, authorValue, changelogValue, now); err != nil {
				return err
			}
			_, err := db.Exec(ctx, "update chichi_workflows set name=?,latest_version=?,active_version=?,updated_at=? where id=?", def.Name, next, next, now, def.ID)
			if err != nil {
				return err
			}
			published = next
			return nil
		})
	})
	if err != nil {
		return 0, err
	}
	if !acquired {
		return 0, errors.New("workflow definition busy")
	}
	return published, nil
}

func (s *DBDefinitionStore) loadVersion(ctx context.Context, id string, version int) (Definition, versionRow, error) {
	var row versionRow
	if !slugPattern.MatchString(id) || version < 1 {
		return Definition{}, row, errors.New("invalid workflow version")
	}
	row, err := db.SelectOne[versionRow](ctx, "select id,workflow_id,version,schema_version,ciphertext,author,changelog,created_at from chichi_workflow_versions where workflow_id=? and version=?", id, version)
	if err != nil {
		return Definition{}, row, err
	}
	raw, err := crypt.DecryptString(ctx, row.Ciphertext)
	if err != nil {
		return Definition{}, row, err
	}
	var def Definition
	if err := json.Unmarshal([]byte(raw), &def); err != nil {
		return Definition{}, row, errors.New("workflow version corrupted")
	}
	return def, row, nil
}

func (s *DBDefinitionStore) GetDefinition(ctx context.Context, id string, version int) (Definition, error) {
	def, _, err := s.loadVersion(ctx, id, version)
	if err != nil {
		return Definition{}, err
	}
	if err := ValidateDefinition(def, BuiltinRegistry()); err != nil {
		return Definition{}, err
	}
	return def, nil
}

func (s *DBDefinitionStore) Active(ctx context.Context, id string) (Definition, int, error) {
	var row struct {
		ActiveVersion int `db:"active_version"`
	}
	var err error
	row, err = db.SelectOne[struct {
		ActiveVersion int `db:"active_version"`
	}](ctx, "select active_version from chichi_workflows where id=?", id)
	if err != nil {
		return Definition{}, 0, err
	}
	if row.ActiveVersion < 1 {
		return Definition{}, 0, errors.New("workflow has no active version")
	}
	def, err := s.GetDefinition(ctx, id, row.ActiveVersion)
	return def, row.ActiveVersion, err
}

func (s *DBDefinitionStore) Rollback(ctx context.Context, id string, target int) error {
	if _, _, err := s.loadVersion(ctx, id, target); err != nil {
		return err
	}
	res, err := db.Exec(ctx, "update chichi_workflows set active_version=?,updated_at=? where id=?", target, time.Now().UTC(), id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil || n != 1 {
		return errors.New("workflow unavailable")
	}
	return nil
}

func (s *DBDefinitionStore) History(ctx context.Context, id string) ([]VersionSummary, error) {
	rows, err := db.Select[versionRow](ctx, "select id,workflow_id,version,schema_version,ciphertext,author,changelog,created_at from chichi_workflow_versions where workflow_id=? order by version desc limit 100", id)
	if err != nil {
		return nil, err
	}
	out := []VersionSummary{}
	// Checksums are derived from decrypted canonical JSON for display without
	// exposing ciphertext.
	for _, row := range rows {
		raw, err := crypt.DecryptString(ctx, row.Ciphertext)
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256([]byte(raw))
		item := VersionSummary{Version: row.Version, Checksum: hex.EncodeToString(sum[:]), CreatedAt: row.CreatedAt}
		if row.Author != nil {
			item.Author = *row.Author
		}
		if row.Changelog != nil {
			item.Changelog = *row.Changelog
		}
		out = append(out, item)
	}
	return out, nil
}

func (s *DBDefinitionStore) List(ctx context.Context, workspace string) ([]WorkflowSummary, error) {
	if workspace == "" {
		workspace = "default"
	}
	return db.Select[WorkflowSummary](ctx, "select id,workspace,name,latest_version,active_version,updated_at from chichi_workflows where workspace=? order by updated_at desc,id limit 100", workspace)
}

func (s *DBDefinitionStore) PendingApprovals(ctx context.Context, limit int) ([]Approval, error) {
	return s.pendingApprovals(ctx, "", limit)
}

// PendingApprovalsForWorkspace returns only approvals whose run belongs to the
// supplied workspace, preventing cross-workspace approval leakage.
func (s *DBDefinitionStore) PendingApprovalsForWorkspace(ctx context.Context, workspace string, limit int) ([]Approval, error) {
	if workspace == "" {
		workspace = "default"
	}
	return s.pendingApprovals(ctx, workspace, limit)
}

func (s *DBDefinitionStore) pendingApprovals(ctx context.Context, workspace string, limit int) ([]Approval, error) {
	if limit < 1 || limit > 100 {
		limit = 50
	}
	query := "select a.id,a.run_id,a.node_id,a.status,a.ciphertext,a.decision,a.decided_by,a.expires_at,a.created_at,a.updated_at from chichi_workflow_approvals a"
	args := []any{}
	if workspace != "" {
		query += " join chichi_workflow_runs r on r.id=a.run_id where a.status=? and r.workspace=?"
		args = append(args, "pending", workspace)
	} else {
		query += " where a.status=?"
		args = append(args, "pending")
	}
	query += " order by a.created_at desc limit ?"
	args = append(args, limit)
	rows, err := db.Select[approvalRow](ctx, query, args...)
	if err != nil {
		return nil, err
	}
	out := make([]Approval, 0, len(rows))
	for _, row := range rows {
		approval := Approval{ID: row.ID, RunID: row.RunID, NodeID: row.NodeID, Status: row.Status, ExpiresAt: row.ExpiresAt, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt}
		raw, err := crypt.DecryptString(ctx, row.Ciphertext)
		if err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(raw), &approval.Request)
		out = append(out, approval)
	}
	return out, nil
}
