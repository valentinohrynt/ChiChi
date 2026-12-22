package adk

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"maps"
	"strings"
	"sync"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/crypt"
	"go.laravel.com/db"

	adksession "google.golang.org/adk/session"
)

// DBSessionService persists ADK sessions and events in ChiChi's existing
// database through the Laravel Go DB abstraction. It intentionally avoids
// ADK's optional GORM storage backend.
type DBSessionService struct{}

const maxPersistedEvents = 40

func NewDBSessionService() *DBSessionService { return &DBSessionService{} }

type snapshot struct {
	State     map[string]any      `json:"state"`
	Events    []*adksession.Event `json:"events"`
	UpdatedAt time.Time           `json:"updated_at"`
}

type sessionRow struct {
	AppName    string    `db:"app_name"`
	UserID     string    `db:"user_id"`
	SessionID  string    `db:"session_id"`
	Ciphertext string    `db:"ciphertext"`
	Revision   string    `db:"revision"`
	UpdatedAt  time.Time `db:"updated_at"`
}

type dbSession struct {
	mu        sync.RWMutex
	appName   string
	userID    string
	sessionID string
	revision  string
	state     map[string]any
	events    []*adksession.Event
	visible   []*adksession.Event
	updatedAt time.Time
}

func (s *dbSession) ID() string              { return s.sessionID }
func (s *dbSession) AppName() string         { return s.appName }
func (s *dbSession) UserID() string          { return s.userID }
func (s *dbSession) State() adksession.State { return &sessionState{session: s} }
func (s *dbSession) Events() adksession.Events {
	s.mu.RLock()
	defer s.mu.RUnlock()
	list := s.visible
	if list == nil {
		list = s.events
	}
	return eventList(list)
}
func (s *dbSession) LastUpdateTime() time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.updatedAt
}

type sessionState struct{ session *dbSession }

func (s *sessionState) Get(key string) (any, error) {
	s.session.mu.RLock()
	defer s.session.mu.RUnlock()
	v, ok := s.session.state[key]
	if !ok {
		return nil, adksession.ErrStateKeyNotExist
	}
	return v, nil
}

func (s *sessionState) Set(key string, value any) error {
	s.session.mu.Lock()
	defer s.session.mu.Unlock()
	if s.session.state == nil {
		s.session.state = map[string]any{}
	}
	s.session.state[key] = value
	return nil
}

func (s *sessionState) All() iter.Seq2[string, any] {
	s.session.mu.RLock()
	copied := maps.Clone(s.session.state)
	s.session.mu.RUnlock()
	return func(yield func(string, any) bool) {
		for k, v := range copied {
			if !yield(k, v) {
				return
			}
		}
	}
}

type eventList []*adksession.Event

func (e eventList) All() iter.Seq[*adksession.Event] {
	return func(yield func(*adksession.Event) bool) {
		for _, event := range e {
			if !yield(event) {
				return
			}
		}
	}
}
func (e eventList) Len() int { return len(e) }
func (e eventList) At(i int) *adksession.Event {
	if i < 0 || i >= len(e) {
		return nil
	}
	return e[i]
}

func sessionDigest(appName, userID, sessionID string) string {
	h := sha256.Sum256([]byte(appName + "\x00" + userID + "\x00" + sessionID))
	return hex.EncodeToString(h[:])
}

func sessionLockKey(appName, userID, sessionID string) string {
	return "chichi:adk:session:" + sessionDigest(appName, userID, sessionID)
}

func randomSessionID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func filterTemporaryState(state map[string]any) map[string]any {
	out := make(map[string]any, len(state))
	for k, v := range state {
		if !strings.HasPrefix(k, adksession.KeyPrefixTemp) {
			out[k] = v
		}
	}
	return out
}

func trimEvent(event *adksession.Event) *adksession.Event {
	if event == nil || len(event.Actions.StateDelta) == 0 {
		return event
	}
	delta := map[string]any{}
	for k, v := range event.Actions.StateDelta {
		if !strings.HasPrefix(k, adksession.KeyPrefixTemp) {
			delta[k] = v
		}
	}
	copyEvent := *event
	copyEvent.Actions.StateDelta = delta
	return &copyEvent
}

func decodeSnapshot(ctx context.Context, row sessionRow) (snapshot, error) {
	var snap snapshot
	raw, err := crypt.DecryptString(ctx, row.Ciphertext)
	if err != nil {
		return snap, err
	}
	if err := json.Unmarshal([]byte(raw), &snap); err != nil {
		return snap, errors.New("decrypting ADK session snapshot failed")
	}
	if snap.State == nil {
		snap.State = map[string]any{}
	}
	if snap.UpdatedAt.IsZero() {
		snap.UpdatedAt = row.UpdatedAt
	}
	return snap, nil
}

func encodeSnapshot(ctx context.Context, snap snapshot) (string, error) {
	raw, err := json.Marshal(snap)
	if err != nil {
		return "", err
	}
	if len(raw) > 2*1024*1024 {
		return "", errors.New("ADK session snapshot too large")
	}
	return crypt.EncryptString(ctx, string(raw))
}

func (s *DBSessionService) Create(ctx context.Context, req *adksession.CreateRequest) (*adksession.CreateResponse, error) {
	if req == nil || req.AppName == "" || req.UserID == "" {
		return nil, errors.New("app_name and user_id are required")
	}
	sessionID := req.SessionID
	if sessionID == "" {
		var err error
		sessionID, err = randomSessionID()
		if err != nil {
			return nil, err
		}
	}
	var createdRevision string
	var createdAt time.Time
	acquired, err := cache.Lock(sessionLockKey(req.AppName, req.UserID, sessionID), 15*time.Second).Run(ctx, func(ctx context.Context) error {
		n, err := db.SelectOne[int64](ctx, "select count(*) from chichi_adk_sessions where app_name=? and user_id=? and session_id=?", req.AppName, req.UserID, sessionID)
		if err != nil {
			return err
		}
		if n > 0 {
			return fmt.Errorf("session %s already exists", sessionID)
		}
		state := maps.Clone(req.State)
		if state == nil {
			state = map[string]any{}
		}
		now := time.Now().UTC()
		createdAt = now
		snap := snapshot{State: filterTemporaryState(state), UpdatedAt: now}
		sealed, err := encodeSnapshot(ctx, snap)
		if err != nil {
			return err
		}
		rev, err := randomSessionID()
		if err != nil {
			return err
		}
		createdRevision = rev
		_, err = db.Exec(ctx, "insert into chichi_adk_sessions (app_name,user_id,session_id,ciphertext,revision,updated_at,created_at) values (?,?,?,?,?,?,?)", req.AppName, req.UserID, sessionID, sealed, rev, now, now)
		return err
	})
	if err != nil {
		return nil, err
	}
	if !acquired {
		return nil, errors.New("ADK session busy")
	}
	return &adksession.CreateResponse{Session: &dbSession{
		appName: req.AppName, userID: req.UserID, sessionID: sessionID,
		revision: createdRevision, state: filterTemporaryState(req.State), updatedAt: createdAt,
	}}, nil
}

var _ adksession.Service = (*DBSessionService)(nil)

func (s *DBSessionService) Get(ctx context.Context, req *adksession.GetRequest) (*adksession.GetResponse, error) {
	if req == nil || req.AppName == "" || req.UserID == "" || req.SessionID == "" {
		return nil, errors.New("app_name, user_id and session_id are required")
	}
	rows, err := db.Select[sessionRow](ctx, "select app_name,user_id,session_id,ciphertext,revision,updated_at from chichi_adk_sessions where app_name=? and user_id=? and session_id=?", req.AppName, req.UserID, req.SessionID)
	if err != nil {
		return nil, err
	}
	if len(rows) != 1 {
		return nil, fmt.Errorf("%w: %s", adksession.ErrNotFound, req.SessionID)
	}
	row := rows[0]
	snap, err := decodeSnapshot(ctx, row)
	if err != nil {
		return nil, err
	}
	events := make([]*adksession.Event, 0, len(snap.Events))
	for _, event := range snap.Events {
		if event == nil {
			continue
		}
		if !req.After.IsZero() && event.Timestamp.Before(req.After) {
			continue
		}
		events = append(events, event)
	}
	if req.NumRecentEvents > 0 && len(events) > req.NumRecentEvents {
		events = events[len(events)-req.NumRecentEvents:]
	}
	sess := &dbSession{
		appName: row.AppName, userID: row.UserID, sessionID: row.SessionID,
		revision: row.Revision, state: snap.State, events: snap.Events, updatedAt: snap.UpdatedAt,
	}
	if req.After.IsZero() && req.NumRecentEvents == 0 {
		sess.visible = sess.events
	} else {
		sess.visible = events
	}
	return &adksession.GetResponse{Session: sess}, nil
}

func (s *DBSessionService) List(ctx context.Context, req *adksession.ListRequest) (*adksession.ListResponse, error) {
	if req == nil || req.AppName == "" {
		return nil, errors.New("app_name is required")
	}
	var rows []sessionRow
	var err error
	if req.UserID != "" {
		rows, err = db.Select[sessionRow](ctx, "select app_name,user_id,session_id,ciphertext,revision,updated_at from chichi_adk_sessions where app_name=? and user_id=? order by updated_at asc,session_id asc limit 200", req.AppName, req.UserID)
	} else {
		rows, err = db.Select[sessionRow](ctx, "select app_name,user_id,session_id,ciphertext,revision,updated_at from chichi_adk_sessions where app_name=? order by updated_at asc,user_id asc,session_id asc limit 200", req.AppName)
	}
	if err != nil {
		return nil, err
	}
	out := make([]adksession.Session, 0, len(rows))
	for _, row := range rows {
		snap, err := decodeSnapshot(ctx, row)
		if err != nil {
			return nil, err
		}
		out = append(out, &dbSession{
			appName: row.AppName, userID: row.UserID, sessionID: row.SessionID,
			state: snap.State, updatedAt: snap.UpdatedAt,
		})
	}
	return &adksession.ListResponse{Sessions: out}, nil
}

func (s *DBSessionService) Delete(ctx context.Context, req *adksession.DeleteRequest) error {
	if req == nil || req.AppName == "" || req.UserID == "" || req.SessionID == "" {
		return errors.New("app_name, user_id and session_id are required")
	}
	_, err := db.Exec(ctx, "delete from chichi_adk_sessions where app_name=? and user_id=? and session_id=?", req.AppName, req.UserID, req.SessionID)
	return err
}

// turnSessionTracker buffers one ADK invocation's session state and events in
// memory. Nothing is written to the shared session store until Commit, so a
// failed attempt, cancellation or process crash cannot leave partial events in
// conversation history. Commit uses optimistic revision checks for DB sessions.
type turnSessionTracker struct {
	adksession.Service
	mu           sync.Mutex
	appName      string
	userID       string
	sessionID    string
	baseExists   bool
	baseRevision string
	working      *dbSession
}

func (t *turnSessionTracker) Get(ctx context.Context, req *adksession.GetRequest) (*adksession.GetResponse, error) {
	if req == nil || req.AppName == "" || req.UserID == "" || req.SessionID == "" {
		return nil, errors.New("app_name, user_id and session_id are required")
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.working != nil {
		return &adksession.GetResponse{Session: t.working}, nil
	}
	got, err := t.Service.Get(ctx, req)
	if err != nil {
		return nil, err
	}
	if got == nil || got.Session == nil {
		return nil, errors.New("ADK session service returned no session")
	}
	state := map[string]any{}
	for key, value := range got.Session.State().All() {
		state[key] = value
	}
	events := []*adksession.Event{}
	for event := range got.Session.Events().All() {
		if event != nil {
			events = append(events, event)
		}
	}
	revision := ""
	if _, isDB := t.Service.(*DBSessionService); isDB {
		if dbSess, ok := got.Session.(*dbSession); ok {
			revision = dbSess.revision
		}
	}
	working := &dbSession{
		appName: req.AppName, userID: req.UserID, sessionID: req.SessionID, revision: revision,
		state: state, events: events, updatedAt: got.Session.LastUpdateTime(),
	}
	t.appName, t.userID, t.sessionID = req.AppName, req.UserID, req.SessionID
	t.baseExists, t.baseRevision, t.working = true, revision, working
	return &adksession.GetResponse{Session: working}, nil
}

func (t *turnSessionTracker) Create(_ context.Context, req *adksession.CreateRequest) (*adksession.CreateResponse, error) {
	if req == nil || req.AppName == "" || req.UserID == "" {
		return nil, errors.New("app_name and user_id are required")
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.working != nil {
		return nil, fmt.Errorf("session %s already exists", req.SessionID)
	}
	sessionID := req.SessionID
	if sessionID == "" {
		var err error
		sessionID, err = randomSessionID()
		if err != nil {
			return nil, err
		}
	}
	state := map[string]any{}
	for key, value := range req.State {
		state[key] = value
	}
	working := &dbSession{
		appName: req.AppName, userID: req.UserID, sessionID: sessionID,
		state: state, updatedAt: time.Now().UTC(),
	}
	t.appName, t.userID, t.sessionID = req.AppName, req.UserID, sessionID
	t.baseExists, t.baseRevision, t.working = false, "", working
	return &adksession.CreateResponse{Session: working}, nil
}

func (t *turnSessionTracker) AppendEvent(_ context.Context, cur adksession.Session, event *adksession.Event) error {
	sess, ok := cur.(*dbSession)
	if !ok {
		return fmt.Errorf("unexpected session type %T", cur)
	}
	if event == nil {
		return errors.New("event is nil")
	}
	if event.Partial {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.working != sess {
		return errors.New("ADK session belongs to another invocation")
	}
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if sess.state == nil {
		sess.state = map[string]any{}
	}
	maps.Copy(sess.state, event.Actions.StateDelta)
	sess.events = append(sess.events, trimEvent(event))
	if len(sess.events) > maxPersistedEvents {
		sess.events = append([]*adksession.Event(nil), sess.events[len(sess.events)-maxPersistedEvents:]...)
	}
	updated := event.Timestamp
	if updated.IsZero() {
		updated = time.Now().UTC()
	}
	sess.updatedAt = updated
	return nil
}

// Commit writes the buffered invocation to the underlying session store.
// Handoff commits persist the pause; failed invocations never call Commit.
func (t *turnSessionTracker) Commit(ctx context.Context) error {
	t.mu.Lock()
	working, appName, userID, sessionID := t.working, t.appName, t.userID, t.sessionID
	baseExists, baseRevision := t.baseExists, t.baseRevision
	t.mu.Unlock()
	if working == nil {
		return nil
	}
	if dbSvc, ok := t.Service.(*DBSessionService); ok {
		return dbSvc.commitTurnSession(ctx, appName, userID, sessionID, baseExists, baseRevision, working)
	}
	working.mu.RLock()
	state := maps.Clone(working.state)
	if state == nil {
		state = map[string]any{}
	}
	state = filterTemporaryState(state)
	events := append([]*adksession.Event(nil), working.events...)
	working.mu.RUnlock()
	if baseExists {
		if err := t.Service.Delete(ctx, &adksession.DeleteRequest{AppName: appName, UserID: userID, SessionID: sessionID}); err != nil {
			return err
		}
	}
	created, err := t.Service.Create(ctx, &adksession.CreateRequest{
		AppName: appName, UserID: userID, SessionID: sessionID, State: state,
	})
	if err != nil {
		return err
	}
	if created == nil || created.Session == nil {
		return errors.New("ADK session commit returned no session")
	}
	for _, event := range events {
		if event == nil {
			continue
		}
		if err := t.Service.AppendEvent(ctx, created.Session, event); err != nil {
			return err
		}
	}
	return nil
}

func (s *DBSessionService) commitTurnSession(ctx context.Context, appName, userID, sessionID string, baseExists bool, baseRevision string, working *dbSession) error {
	if working == nil {
		return nil
	}
	acquired, err := cache.Lock(sessionLockKey(appName, userID, sessionID), 15*time.Second).Run(ctx, func(ctx context.Context) error {
		working.mu.RLock()
		state := maps.Clone(working.state)
		if state == nil {
			state = map[string]any{}
		}
		state = filterTemporaryState(state)
		events := make([]*adksession.Event, 0, len(working.events))
		for _, event := range working.events {
			if event != nil {
				events = append(events, event)
			}
		}
		updated := working.updatedAt
		working.mu.RUnlock()
		if updated.IsZero() {
			updated = time.Now().UTC()
		}
		sealed, err := encodeSnapshot(ctx, snapshot{State: state, Events: events, UpdatedAt: updated})
		if err != nil {
			return err
		}
		revision, err := randomSessionID()
		if err != nil {
			return err
		}
		rows, err := db.Select[sessionRow](ctx, "select app_name,user_id,session_id,ciphertext,revision,updated_at from chichi_adk_sessions where app_name=? and user_id=? and session_id=?", appName, userID, sessionID)
		if err != nil {
			return err
		}
		if baseExists {
			if len(rows) != 1 || rows[0].Revision != baseRevision {
				return errors.New("ADK session revision changed")
			}
			res, err := db.Exec(ctx, "update chichi_adk_sessions set ciphertext=?,revision=?,updated_at=? where app_name=? and user_id=? and session_id=? and revision=?", sealed, revision, updated, appName, userID, sessionID, baseRevision)
			if err != nil {
				return err
			}
			affected, err := res.RowsAffected()
			if err != nil {
				return err
			}
			if affected != 1 {
				return errors.New("ADK session revision changed")
			}
		} else {
			if len(rows) != 0 {
				return errors.New("ADK session revision changed")
			}
			now := time.Now().UTC()
			if _, err := db.Exec(ctx, "insert into chichi_adk_sessions (app_name,user_id,session_id,ciphertext,revision,updated_at,created_at) values (?,?,?,?,?,?,?)", appName, userID, sessionID, sealed, revision, updated, now); err != nil {
				return err
			}
		}
		working.mu.Lock()
		working.revision = revision
		working.updatedAt = updated
		working.mu.Unlock()
		return nil
	})
	if err != nil {
		return err
	}
	if !acquired {
		return errors.New("ADK session busy")
	}
	return nil
}

func (s *DBSessionService) AppendEvent(ctx context.Context, cur adksession.Session, event *adksession.Event) error {
	sess, ok := cur.(*dbSession)
	if !ok {
		return fmt.Errorf("unexpected session type %T", cur)
	}
	if event == nil {
		return errors.New("event is nil")
	}
	if event.Partial {
		return nil
	}
	acquired, err := cache.Lock(sessionLockKey(sess.appName, sess.userID, sess.sessionID), 15*time.Second).Run(ctx, func(ctx context.Context) error {
		sess.mu.Lock()
		defer sess.mu.Unlock()
		rows, err := db.Select[sessionRow](ctx, "select app_name,user_id,session_id,ciphertext,revision,updated_at from chichi_adk_sessions where app_name=? and user_id=? and session_id=?", sess.appName, sess.userID, sess.sessionID)
		if err != nil {
			return err
		}
		if len(rows) != 1 {
			return fmt.Errorf("%w: %s", adksession.ErrNotFound, sess.sessionID)
		}
		if rows[0].Revision != sess.revision {
			return errors.New("ADK session revision changed")
		}
		if sess.state == nil {
			sess.state = map[string]any{}
		}
		maps.Copy(sess.state, event.Actions.StateDelta)
		trimmed := trimEvent(event)
		sess.events = append(sess.events, trimmed)
		if len(sess.events) > maxPersistedEvents {
			sess.events = append([]*adksession.Event(nil), sess.events[len(sess.events)-maxPersistedEvents:]...)
		}
		if sess.visible == nil || len(sess.visible) >= len(sess.events)-1 || len(sess.visible) > len(sess.events) {
			sess.visible = sess.events
		}
		updated := event.Timestamp
		if updated.IsZero() {
			updated = time.Now().UTC()
		}
		sess.updatedAt = updated
		next, err := randomSessionID()
		if err != nil {
			return err
		}
		// Temporary state exists for the live invocation only and is never
		// persisted across process restarts.
		snap := snapshot{State: filterTemporaryState(sess.state), Events: sess.events, UpdatedAt: updated}
		sealed, err := encodeSnapshot(ctx, snap)
		if err != nil {
			return err
		}
		res, err := db.Exec(ctx, "update chichi_adk_sessions set ciphertext=?,revision=?,updated_at=? where app_name=? and user_id=? and session_id=? and revision=?", sealed, next, updated, sess.appName, sess.userID, sess.sessionID, sess.revision)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil || n != 1 {
			return errors.New("ADK session revision changed")
		}
		sess.revision = next
		return nil
	})
	if err != nil {
		return err
	}
	if !acquired {
		return errors.New("ADK session busy")
	}
	return nil
}
