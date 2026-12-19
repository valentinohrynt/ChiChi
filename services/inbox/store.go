package inbox

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"app/services/gateways"
	"app/services/legacy"
	"app/services/queuerouting"
	"app/services/requests"
	"go.laravel.com/cache"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/queue"
)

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
	GenerationAttempts int       `json:"-"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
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
	acquired, err := cache.Lock("chichi:ingest:"+key, 30*time.Second).Run(ctx, func(ctx context.Context) error {
		legacyKey := legacy.PHPKey([]string{gateway, m.Account, m.Chat, m.ID})
		keys := []string{legacyKey}
		if gateway == "gowa" {
			keys = append(keys, legacy.PHPKey([]string{m.Account, m.Chat, m.ID}))
		}
		n, e := db.SelectOne[int64](ctx, "select count(*) from chichi_legacy_keys where event_key in (?)", db.In(keys))
		if e != nil {
			return e
		}
		if n > 0 {
			duplicate = true
			return nil
		}
		existing, e := db.Select[Row](ctx, "select * from chichi_messages where event_key = ?", key)
		if e != nil {
			return e
		}
		if len(existing) > 0 {
			duplicate = true
			return nil
		}
		now := time.Now().UTC()
		_, e = db.Exec(ctx, "insert into chichi_messages (event_key,scope,gateway_id,route_hash,payload,status,created_at,updated_at,chat_key) values (?,?,?,?,?,?,?,?,?)", key, scope, gateway, c.RouteHash(), sealed, "pending", now, now, gateways.ChatKey(gateway, m.Account, m.Chat))
		return e
	})
	if err != nil {
		return false, err
	}
	if !acquired {
		return false, errors.New("ingest busy")
	}
	// The inbox itself is durable; scheduled recovery covers the commit-to-dispatch gap.
	// A duplicate dispatch is harmless: workers lock the scope and check the row state.
	if duplicate {
		return true, nil
	}
	if _, err = queue.OnQueue(queuerouting.Conversation(scope)).Dispatch(ctx, Process{EventKey: key}); err != nil {
		return duplicate, err
	}
	return duplicate, nil
}
func Load(ctx context.Context, key string) (Row, error) {
	return db.SelectOne[Row](ctx, "select * from chichi_messages where event_key = ?", key)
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
	// Pending/ready rows have not reached the external send boundary.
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
		} else {
			_, err = queue.OnQueue(queuerouting.Conversation(r.Scope)).Dispatch(ctx, Process{EventKey: r.EventKey})
		}
		if err != nil {
			return err
		}
	}
	return nil
}
