package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"sync"
	"time"
)

// MemoryStore is a bounded test/embedded workflow store. Production
// deployments should use DBStore so runs survive process restarts.
type MemoryStore struct {
	mu          sync.RWMutex
	runs        map[string][]byte
	events      map[string][]Event
	checkpoints map[string][]Checkpoint
	approvals   map[string]Approval
	nextEventID int64
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		runs: map[string][]byte{}, events: map[string][]Event{}, checkpoints: map[string][]Checkpoint{},
		approvals: map[string]Approval{},
	}
}

func cloneJSON[T any](value T) (T, error) {
	var out T
	raw, err := json.Marshal(value)
	if err != nil {
		return out, err
	}
	err = json.Unmarshal(raw, &out)
	return out, err
}

func (m *MemoryStore) SaveRun(_ context.Context, run *Run) error {
	if run == nil || run.ID == "" {
		return errors.New("invalid run")
	}
	raw, err := json.Marshal(run)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.runs) > 5000 {
		return errors.New("in-memory workflow run limit reached")
	}
	m.runs[run.ID] = raw
	return nil
}

func (m *MemoryStore) GetRun(_ context.Context, id string) (*Run, error) {
	m.mu.RLock()
	raw, ok := m.runs[id]
	m.mu.RUnlock()
	if !ok {
		return nil, errors.New("workflow run not found")
	}
	var run Run
	if err := json.Unmarshal(raw, &run); err != nil {
		return nil, err
	}
	return &run, nil
}

func (m *MemoryStore) FindRunByIdempotency(_ context.Context, workspace, key string) (*Run, error) {
	if key == "" {
		return nil, errors.New("idempotency key required")
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, raw := range m.runs {
		var run Run
		if json.Unmarshal(raw, &run) == nil && run.IdempotencyKey == key && run.Workspace == workspace {
			return &run, nil
		}
	}
	return nil, errors.New("workflow run not found")
}

func (m *MemoryStore) AppendEvent(_ context.Context, event Event) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextEventID++
	event.ID = m.nextEventID
	m.events[event.RunID] = append(m.events[event.RunID], event)
	return nil
}

func (m *MemoryStore) ListEvents(_ context.Context, runID string) ([]Event, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return append([]Event(nil), m.events[runID]...), nil
}

func (m *MemoryStore) SaveCheckpoint(_ context.Context, checkpoint Checkpoint) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.checkpoints[checkpoint.RunID] = append(m.checkpoints[checkpoint.RunID], checkpoint)
	return nil
}

func (m *MemoryStore) LatestCheckpoint(_ context.Context, runID string) (Checkpoint, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	list := m.checkpoints[runID]
	if len(list) == 0 {
		return Checkpoint{}, errors.New("checkpoint not found")
	}
	return list[len(list)-1], nil
}

func (m *MemoryStore) CreateApproval(_ context.Context, approval Approval) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.approvals[approval.ID]; exists {
		return errors.New("approval already exists")
	}
	m.approvals[approval.ID] = approval
	return nil
}

func (m *MemoryStore) GetApproval(_ context.Context, id string) (Approval, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	approval, ok := m.approvals[id]
	if !ok {
		return Approval{}, errors.New("approval not found")
	}
	return approval, nil
}

func (m *MemoryStore) ResolveApproval(_ context.Context, id, decision, by string, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	approval, ok := m.approvals[id]
	if !ok {
		return errors.New("approval not found")
	}
	if approval.Status != "pending" {
		return errors.New("approval already resolved")
	}
	if at.After(approval.ExpiresAt) {
		return errors.New("approval expired")
	}
	approval.Status = decision
	approval.Decision = decision
	approval.DecidedBy = by
	approval.UpdatedAt = at
	m.approvals[id] = approval
	return nil
}

func (m *MemoryStore) Approvals(runID string) []Approval {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := []Approval{}
	for _, approval := range m.approvals {
		if approval.RunID == runID {
			out = append(out, approval)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out
}
