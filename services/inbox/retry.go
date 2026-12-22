package inbox

import (
	"context"
	"errors"
	"time"

	"app/services"
	"app/services/operators"
	"app/services/queuerouting"
	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/queue"
)

const MaxAutoDeliveryRetries = 3

func retryableDeliveryState(status string) bool {
	return status == "delivery_rejected" || status == "delivery_deferred"
}

func autoRetryDelay(previousRetries int) time.Duration {
	switch previousRetries {
	case 0:
		return time.Minute
	case 1:
		return 5 * time.Minute
	default:
		return 15 * time.Minute
	}
}

// settleDeliveryRetry schedules bounded automatic retries for gateway-rejected
// or deferred replies. Ambiguous outcomes are never automatically replayed.
func settleDeliveryRetry(ctx context.Context, key, state string, previousRetries int) error {
	now := time.Now().UTC()
	if !retryableDeliveryState(state) {
		_, err := db.Exec(ctx, "update chichi_messages set next_retry_at=null where event_key=?", key)
		return err
	}
	if previousRetries >= MaxAutoDeliveryRetries {
		_, err := db.Exec(ctx, "update chichi_messages set next_retry_at=null, updated_at=? where event_key=? and status=?", now, key, state)
		return err
	}
	next := now.Add(autoRetryDelay(previousRetries))
	_, err := db.Exec(ctx, "update chichi_messages set delivery_retry_count=?, next_retry_at=?, updated_at=? where event_key=? and status=?", previousRetries+1, next, now, key, state)
	return err
}

func clearRetrySchedule(ctx context.Context, key string) error {
	_, err := db.Exec(ctx, "update chichi_messages set next_retry_at=null where event_key=?", key)
	return err
}

// recoverDeliveryRetries dispatches due automatic retries only for the latest
// message in a conversation, never while paused, and only when live automatic
// replies remain authorized. Unknown or ambiguous deliveries are excluded.
func recoverDeliveryRetries(ctx context.Context, s *services.Services) error {
	if s == nil || !s.LiveEnabled || s.GatewayConfigInvalid || !s.AutomaticRepliesEnabled() {
		return nil
	}
	now := time.Now().UTC()
	rows, err := db.Select[Row](ctx, "select * from chichi_messages where status in ('delivery_rejected','delivery_deferred') and answer is not null and next_retry_at is not null and next_retry_at <= ? order by id limit 100", now)
	if err != nil {
		return err
	}
	for _, candidate := range rows {
		dispatch := false
		acquired, err := cache.Lock("chichi:conversation:"+candidate.Scope, 200*time.Second).Run(ctx, func(ctx context.Context) error {
			r, err := Load(ctx, candidate.EventKey)
			if err != nil {
				return err
			}
			if !retryableDeliveryState(r.Status) || r.Answer == nil || r.NextRetryAt == nil {
				return nil
			}
			if r.NextRetryAt.After(time.Now().UTC()) {
				return nil
			}
			paused, err := db.SelectOne[int64](ctx, "select count(*) from chichi_controls where scope=? and paused=?", r.Scope, true)
			if err != nil {
				return err
			}
			newer, err := db.SelectOne[int64](ctx, "select count(*) from chichi_messages where scope=? and id>? and status!='erased'", r.Scope, r.ID)
			if err != nil {
				return err
			}
			if paused > 0 || newer > 0 {
				return clearRetrySchedule(ctx, r.EventKey)
			}
			result, err := db.Exec(ctx, "update chichi_messages set status='ready', next_retry_at=null, updated_at=? where event_key=? and status=? and next_retry_at is not null", time.Now().UTC(), r.EventKey, r.Status)
			if err != nil {
				return err
			}
			n, err := result.RowsAffected()
			if err != nil {
				return err
			}
			dispatch = n == 1
			return nil
		})
		if err != nil {
			return err
		}
		if !acquired || !dispatch {
			continue
		}
		if _, err = queue.OnQueue(queuerouting.Conversation(candidate.Scope)).Dispatch(ctx, Process{EventKey: candidate.EventKey}); err != nil {
			return err
		}
	}
	return nil
}

// Retry requeues one failed conversation turn by explicit operator action.
// Rejected/deferred replies reuse the prepared answer; generation failures
// prepare a fresh answer. Unknown outcomes require explicit confirmation because
// a retry can duplicate a message that reached the customer.
func Retry(ctx context.Context, id int64, confirm bool) error {
	row, err := db.SelectOne[Row](ctx, "select * from chichi_messages where id=? and status!='erased'", id)
	if err != nil {
		return errors.New("Message not found.")
	}
	dispatch := false
	acquired, err := cache.Lock("chichi:conversation:"+row.Scope, 200*time.Second).Run(ctx, func(ctx context.Context) error {
		r, err := Load(ctx, row.EventKey)
		if err != nil {
			return errors.New("Message unavailable.")
		}
		if !operators.CanScope(ctx, r.Scope) {
			return errors.New("Contact access denied.")
		}
		if r.Status == "erased" {
			return errors.New("Conversation is erased.")
		}
		s := services.From(ctx)
		if !s.LiveEnabled || s.GatewayConfigInvalid || !s.AutomaticRepliesEnabled() {
			return errors.New("Enable live automatic replies before retrying.")
		}
		paused, err := db.SelectOne[int64](ctx, "select count(*) from chichi_controls where scope=? and paused=?", r.Scope, true)
		if err != nil {
			return errors.New("Conversation state unavailable.")
		}
		if paused > 0 {
			return errors.New("Resume the conversation before retrying.")
		}
		next := ""
		switch r.Status {
		case "delivery_rejected", "delivery_deferred":
			if r.Answer == nil {
				return errors.New("No prepared reply is available to retry.")
			}
			next = "ready"
		case "delivery_unknown", "unknown":
			if !confirm {
				return errors.New("Verify the original channel first and confirm the retry; this may send a duplicate.")
			}
			if r.Answer == nil {
				return errors.New("No prepared reply is available to retry.")
			}
			next = "ready"
		case "failed", "gateway_unavailable":
			next = "pending"
		default:
			return errors.New("This message cannot be retried in its current state.")
		}
		now := time.Now().UTC()
		var result interface {
			RowsAffected() (int64, error)
		}
		if next == "ready" {
			result, err = db.Exec(ctx, "update chichi_messages set status='ready', next_retry_at=null, delivery_retry_count=0, outgoing_id=null, updated_at=? where event_key=? and status=?", now, r.EventKey, r.Status)
		} else {
			result, err = db.Exec(ctx, "update chichi_messages set status='pending', generation_attempts=0, answer=null, outgoing_id=null, next_retry_at=null, delivery_retry_count=0, updated_at=? where event_key=? and status=?", now, r.EventKey, r.Status)
		}
		if err != nil {
			return errors.New("Retry could not be saved.")
		}
		n, err := result.RowsAffected()
		if err != nil {
			return errors.New("Retry could not be saved.")
		}
		if n != 1 {
			return errors.New("Message state changed; reload and try again.")
		}
		dispatch = true
		return nil
	})
	if err != nil {
		return err
	}
	if !acquired {
		return errors.New("Conversation is busy; try again.")
	}
	if dispatch {
		if _, err = queue.OnQueue(queuerouting.Conversation(row.Scope)).Dispatch(ctx, Process{EventKey: row.EventKey}); err != nil {
			return errors.New("Retry could not be queued; try again.")
		}
	}
	return nil
}
