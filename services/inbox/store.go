package inbox

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"app/services"
	"app/services/gateways"
	"app/services/legacy"
	"app/services/queuerouting"
	"app/services/requests"
	"go.laravel.com/cache"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/queue"
)

const StatusStored = "stored"

type Row struct {
	AgentTrace         *string   `json:"-"`
	StudioRevision     *string   `json:"-"`
	AgentID            *string   `json:"-"`
	PrivateSource      *string   `json:"-"`
	PrivateRevision    *string   `json:"-"`
	ID                 int64     `json:"id"`
	EventKey           string    `json:"-"`
	Scope              string    `json:"scope"`
	GatewayID          string    `db:"gateway_id" json:"gateway"`
	RouteHash          string    `json:"-"`
	Payload            string    `json:"-"`
	Transcript         *string   `json:"-"`
	Answer             *string   `json:"-"`
	Status             string    `json:"status"`
	OutgoingID         *string   `db:"outgoing_id" json:"-"`
	ChatKey            *string   `json:"-"`
	RemoteChange       *string   `json:"remote_change"`
	OutgoingChange     *string   `json:"outgoing_change"`
	Receipt            *string   `json:"receipt"`
	GenerationAttempts  int        `json:"-"`
	DeliveryRetryCount  int        `db:"delivery_retry_count" json:"delivery_retry_count"`
	NextRetryAt         *time.Time `db:"next_retry_at" json:"next_retry_at,omitempty"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

func existingInbound(ctx context.Context, gateway string, m gateways.Message, key string) (bool, error) {
	legacyKey := legacy.PHPKey([]string{gateway, m.Account, m.Chat, m.ID})
	keys := []string{legacyKey}
	if gateway == "gowa" {
		keys = append(keys, legacy.PHPKey([]string{m.Account, m.Chat, m.ID}))
	}
	n, e := db.SelectOne[int64](ctx, "select count(*) from chichi_legacy_keys where event_key in (?)", db.In(keys))
	if e != nil {
		return false, e
	}
	if n > 0 {
		return true, nil
	}
	existing, e := db.Select[Row](ctx, "select * from chichi_messages where event_key = ?", key)
	if e != nil {
		return false, e
	}
	return len(existing) > 0, nil
}

func Enqueue(ctx context.Context, gateway string, c gateways.Connection, m gateways.Message) (bool, error) {
	scope, key := m.Keys(gateway)
	raw, err := json.Marshal(m)
	if err != nil {
		return false, err
	}
	sealed, err := crypt.EncryptString(ctx, string(raw))
	if err != nil {
		return false, err
	}
	duplicate := false
	lock := cache.Lock("chichi:ingest:"+scope, 30*time.Second)
	if err = acquireIngestLock(ctx, lock); err != nil {
		return false, err
	}
	defer func() { _, _ = lock.Release(ctx) }()
	err = func() error {
		dup, e := existingInbound(ctx, gateway, m, key)
		if e != nil {
			return e
		}
		if dup {
			duplicate = true
			return nil
		}
		now := time.Now().UTC()
		if _, e = db.Exec(ctx, "insert into chichi_messages (event_key,scope,gateway_id,route_hash,payload,status,created_at,updated_at,chat_key) values (?,?,?,?,?,?,?,?,?)", key, scope, gateway, c.RouteHash(), sealed, "pending", now, now, gateways.ChatKey(gateway, m.Account, m.Chat)); e != nil {
			return e
		}
		// Dispatch inside the per-conversation ingest lock so job order matches
		// message ID order; otherwise a burst of same-scope webhooks can enqueue
		// later turns first and hit the earlier-turn guard repeatedly.
		_, e = queue.OnQueue(queuerouting.Conversation(scope)).Dispatch(ctx, Process{EventKey: key})
		return e
	}()
	if err != nil {
		return false, err
	}
	// The inbox itself is durable; scheduled recovery covers any commit-to-dispatch gap.
	// A duplicate dispatch is harmless: workers lock the scope and check the row state.
	return duplicate, nil
}

// StoreInbound durably persists an inbound message without creating an
// executable AI auto-reply job. Stored rows have no transition into the
// pending/ready lifecycle; an explicit future operator action is required to
// move them into another mode.
func StoreInbound(ctx context.Context, gateway string, c gateways.Connection, m gateways.Message) (bool, error) {
	scope, key := m.Keys(gateway)
	raw, err := json.Marshal(m)
	if err != nil {
		return false, err
	}
	sealed, err := crypt.EncryptString(ctx, string(raw))
	if err != nil {
		return false, err
	}
	duplicate := false
	lock := cache.Lock("chichi:ingest:"+scope, 30*time.Second)
	if err = acquireIngestLock(ctx, lock); err != nil {
		return false, err
	}
	defer func() { _, _ = lock.Release(ctx) }()
	err = db.Transaction(ctx, func(ctx context.Context) error {
		dup, e := existingInbound(ctx, gateway, m, key)
		if e != nil {
			return e
		}
		if dup {
			duplicate = true
			return nil
		}
		now := time.Now().UTC()
		_, e = db.Exec(ctx, "insert into chichi_messages (event_key,scope,gateway_id,route_hash,payload,status,created_at,updated_at,chat_key) values (?,?,?,?,?,?,?,?,?)", key, scope, gateway, c.RouteHash(), sealed, StatusStored, now, now, gateways.ChatKey(gateway, m.Account, m.Chat))
		return e
	})
	if err != nil {
		return false, err
	}
	return duplicate, nil
}
func Load(ctx context.Context, key string) (Row, error) {
	return db.SelectOne[Row](ctx, "select * from chichi_messages where event_key = ?", key)
}

// acquireIngestLock polls a shared cache lock at a bounded short interval so
// concurrent messages for one conversation are inserted and dispatched in
// order without the 250ms polling latency of the generic blocking helper.
func acquireIngestLock(ctx context.Context, lock *cache.AtomicLock) error {
	deadline := time.Now().Add(5 * time.Second)
	for {
		ok, err := lock.Acquire(ctx)
		if err != nil {
			return err
		}
		if ok {
			return nil
		}
		if !time.Now().Before(deadline) {
			return errors.New("ingest busy")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
}
func (r Row) Message(ctx context.Context) (gateways.Message, error) {
	var m gateways.Message
	raw, err := crypt.DecryptString(ctx, r.Payload)
	if err != nil {
		return m, err
	}
	err = json.Unmarshal([]byte(raw), &m)
	return m, err
}
func Set(ctx context.Context, key, from, to string, answer *string, remote *string) (bool, error) {
	r, err := db.Exec(ctx, "update chichi_messages set status=?,answer=?,outgoing_id=?,updated_at=? where event_key=? and status=?", to, answer, remote, time.Now().UTC(), key, from)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n == 1, err
}
func Recover(ctx context.Context) error {
	s := services.From(ctx)
	if _, err := db.Exec(ctx, "update chichi_operator_media set status='delivery_unknown',updated_at=? where status='sending' and updated_at<?", time.Now().UTC(), time.Now().UTC().Add(-5*time.Minute)); err != nil {
		return err
	}
	if err := requests.RecoverProviderBookings(ctx); err != nil {
		return err
	}
	_, err := db.Exec(ctx, "update chichi_requests set status='unknown',updated_at=? where status='processing' and updated_at<?", time.Now().UTC(), time.Now().UTC().Add(-5*time.Minute))
	if err != nil {
		return err
	}
	// Never replay sending rows. A crash after the external call has an unknown outcome.
	// Pending/ready rows are auto-reply work and require both inbound and
	// automatic-reply authorization; stored rows never enter this query.
	rows, err := db.Select[Row](ctx, "select * from chichi_messages where status in ('pending','ready','manual_ready','sending') and updated_at < ? order by id limit 100", time.Now().UTC().Add(-5*time.Minute))
	if err != nil {
		return err
	}
	for _, r := range rows {
		if r.Status == "sending" {
			_, err = cache.Lock("chichi:conversation:"+r.Scope, 200*time.Second).Run(ctx, func(ctx context.Context) error {
				_, e := Set(ctx, r.EventKey, "sending", "delivery_unknown", r.Answer, nil)
				return e
			})
			if err != nil {
				return err
			}
			continue
		}
		if !s.LiveEnabled || s.GatewayConfigInvalid {
			continue
		}
		if (r.Status == "pending" || r.Status == "ready") && !s.AutomaticRepliesEnabled() {
			continue
		}
		_, err = queue.OnQueue(queuerouting.Conversation(r.Scope)).Dispatch(ctx, Process{EventKey: r.EventKey})
		if err != nil {
			return err
		}
	}
	return recoverDeliveryRetries(ctx, s)
}
