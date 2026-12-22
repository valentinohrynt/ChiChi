package inbox

import (
	"app/services"
	"app/services/observability"
	"app/services/requests"
	"context"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"log/slog"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

var redact = regexp.MustCompile("(?i)[a-z0-9._%+-]+@[a-z0-9.-]+[.][a-z]{2,}|[+]?[0-9][0-9 .-]{7,}[0-9]")

func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
func OlderContext(ctx context.Context, r Row) (string, error) {
	if !services.From(ctx).MemoryEnabled {
		return "", nil
	}
	boundary, e := transactionBoundary(ctx, r)
	if e != nil {
		return "", e
	}
	rows, e := db.Select[Row](ctx, "select * from chichi_messages where scope=? and id<? and id>=? and status='sent' and private_source is null and remote_change is null and outgoing_change is null and created_at>=? and created_at<? order by id desc limit 12", r.Scope, r.ID, boundary, r.CreatedAt.Add(-30*24*time.Hour), r.CreatedAt.Add(-30*time.Minute))
	if e != nil {
		return "", e
	}
	parts := []string{}
	for i := len(rows) - 1; i >= 0; i-- {
		x := rows[i]
		m, e := x.Message(ctx)
		if e != nil {
			return "", e
		}
		if _, _, ok := requests.Command(m.Text); ok {
			continue
		}
		if x.Answer != nil {
			a, e := crypt.DecryptString(ctx, *x.Answer)
			if e != nil {
				return "", e
			}
			if strings.Contains(a, "CONFIRM ") {
				continue
			}
		}
		text := m.Text
		if x.Transcript != nil {
			t, e := crypt.DecryptString(ctx, *x.Transcript)
			if e != nil {
				return "", e
			}
			text += " " + t
		}
		parts = append(parts, "Customer: "+clip(redact.ReplaceAllString(text, "[redacted]"), 200))
	}
	return clip(strings.Join(parts, "\n"), 2000), nil
}
func Prune(ctx context.Context) error {
	days := services.From(ctx).RetentionDays
	if days < 1 || days > 3650 {
		return nil
	}
	type candidate struct {
		ID    int64
		Scope string
	}
	cutoff := time.Now().UTC().Add(-time.Duration(days) * 24 * time.Hour)
	rows, e := db.Select[candidate](ctx, "select max(id) as id,scope from chichi_messages where status!='erased' group by scope having max(created_at)<? order by max(created_at) limit 30", cutoff)
	if e != nil {
		return e
	}
	erasedConversations := 0
	for _, r := range rows {
		if eraseBefore(ctx, r.ID, cutoff) == nil {
			erasedConversations++
		}
	}
	adkSessions, webchatSessions, webchatMessages, e := pruneStaleSessions(ctx, cutoff)
	if e != nil {
		return e
	}
	if erasedConversations > 0 || adkSessions > 0 || webchatSessions > 0 || webchatMessages > 0 {
		slog.InfoContext(ctx, "retention_pruned", "retention_days", days, "erased_conversations", erasedConversations, "adk_sessions", adkSessions, "webchat_sessions", webchatSessions, "webchat_messages", webchatMessages)
		if e = observability.RecordAudit(ctx, observability.AuditEvent{Workspace: "default", Actor: "system:retention", Action: "retention.prune", ResourceType: "workspace", ResourceID: "default", Outcome: "success", Details: map[string]any{"retention_days": days, "erased_conversations": erasedConversations, "adk_sessions": adkSessions, "webchat_sessions": webchatSessions, "webchat_messages": webchatMessages}}); e != nil {
			return e
		}
	}
	return nil
}

// pruneStaleSessions removes only encrypted agent/webchat session rows older
// than the configured conversation retention period. Business messages,
// requests, revenue, audit events and traces are not deleted here. The
// bounded batches and workspace filter keep cleanup retry-safe.
func pruneStaleSessions(ctx context.Context, cutoff time.Time) (adkSessions, webchatSessions, webchatMessages int, err error) {
	type adkRow struct {
		AppName   string `db:"app_name"`
		UserID    string `db:"user_id"`
		SessionID string `db:"session_id"`
	}
	rows, e := db.Select[adkRow](ctx, "select app_name,user_id,session_id from chichi_adk_sessions where app_name=? and user_id=? and updated_at<? order by updated_at asc limit 100", "chichi", "default", cutoff)
	if e != nil {
		return 0, 0, 0, e
	}
	for _, r := range rows {
		res, delErr := db.Exec(ctx, "delete from chichi_adk_sessions where app_name=? and user_id=? and session_id=? and updated_at<?", r.AppName, r.UserID, r.SessionID, cutoff)
		if delErr != nil {
			return adkSessions, webchatSessions, webchatMessages, delErr
		}
		if n, _ := res.RowsAffected(); n == 1 {
			adkSessions++
		}
	}
	type webchatRow struct {
		ID             string `db:"id"`
		ConversationID string `db:"conversation_id"`
	}
	sessions, e := db.Select[webchatRow](ctx, "select id,conversation_id from chichi_webchat_sessions where workspace=? and last_seen_at<? order by last_seen_at asc limit 100", "default", cutoff)
	if e != nil {
		return adkSessions, webchatSessions, webchatMessages, e
	}
	for _, s := range sessions {
		removedMessages := int64(0)
		if e = db.Transaction(ctx, func(ctx context.Context) error {
			res, e := db.Exec(ctx, "delete from chichi_webchat_messages where workspace=? and conversation_id=?", "default", s.ConversationID)
			if e != nil {
				return e
			}
			removedMessages, _ = res.RowsAffected()
			res, e = db.Exec(ctx, "delete from chichi_webchat_sessions where workspace=? and id=? and last_seen_at<?", "default", s.ID, cutoff)
			if e != nil {
				return e
			}
			n, e := res.RowsAffected()
			if e != nil {
				return e
			}
			if n != 1 {
				return nil
			}
			webchatSessions++
			webchatMessages += int(removedMessages)
			return nil
		}); e != nil {
			return adkSessions, webchatSessions, webchatMessages, e
		}
	}
	return adkSessions, webchatSessions, webchatMessages, nil
}

// Keep the transaction receipt and subsequent turns, but stop injecting the
// previous shopping context after submission (including uncertain outcomes).
// Explicit quoted references are resolved separately.
func transactionBoundary(ctx context.Context, r Row) (int64, error) {
	if !services.From(ctx).ContextBoundaries {
		return 0, nil
	}
	return db.SelectOne[int64](ctx, "select coalesce(max(confirmation_message_id),0) from chichi_requests where scope=? and confirmation_message_id<? and status in ('received','processing','confirmed','unknown','rejected')", r.Scope, r.ID)
}
