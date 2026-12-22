// Package acceptancebudget enforces an isolated acceptance-run ceiling on
// actual external model-generation requests. It is inactive unless
// CHICHI_ACCEPTANCE_BUDGET_ID is set for the process; each reservation is
// atomic across processes sharing the same database and is never refunded.
package acceptancebudget

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"app/services/runtimeoptions"
	"go.laravel.com/db"
)

const DefaultMaxRequests = 5

var (
	ErrExhausted     = errors.New("acceptance model request budget exhausted")
	ErrInvalidConfig = errors.New("acceptance model request budget configuration invalid")
)

var budgetIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// RequestMeta records routing context for budget metadata; it never contains
// credentials or request contents.
type RequestMeta struct {
	Retry    bool
	Fallback bool
	RouteID  string
}

type metaKey struct{}

// WithRequestMeta merges retry/fallback attribution into ctx.
func WithRequestMeta(ctx context.Context, meta RequestMeta) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	merged := RequestMetaFrom(ctx)
	merged.Retry = merged.Retry || meta.Retry
	merged.Fallback = merged.Fallback || meta.Fallback
	if meta.RouteID != "" {
		merged.RouteID = meta.RouteID
	}
	return context.WithValue(ctx, metaKey{}, merged)
}

// RequestMetaFrom returns routing metadata previously attached to ctx.
func RequestMetaFrom(ctx context.Context) RequestMeta {
	if ctx == nil {
		return RequestMeta{}
	}
	if meta, ok := ctx.Value(metaKey{}).(RequestMeta); ok {
		return meta
	}
	return RequestMeta{}
}

type Reservation struct {
	Active      bool
	ID          int64
	BudgetID    string
	Sequence    int
	MaxRequests int
}

type Status struct {
	Active      bool   `json:"active"`
	BudgetID    string `json:"budget_id,omitempty"`
	MaxRequests int    `json:"max_requests,omitempty"`
	Reserved    int    `json:"reserved,omitempty"`
	Remaining   int    `json:"remaining,omitempty"`
	ProcessID   string `json:"process_id,omitempty"`
}

type budgetRow struct {
	BudgetID         string `db:"budget_id"`
	MaxRequests      int    `db:"max_requests"`
	ReservedRequests int    `db:"reserved_requests"`
}

func loadConfig() (string, int, bool, error) {
	id := strings.TrimSpace(runtimeoptions.Get("CHICHI_ACCEPTANCE_BUDGET_ID"))
	rawMax := strings.TrimSpace(runtimeoptions.Get("CHICHI_ACCEPTANCE_MAX_MODEL_REQUESTS"))
	if id == "" {
		if rawMax != "" {
			return "", 0, false, fmt.Errorf("%w: max requests configured without budget ID", ErrInvalidConfig)
		}
		return "", 0, false, nil
	}
	if !budgetIDPattern.MatchString(id) {
		return "", 0, false, fmt.Errorf("%w: invalid budget ID", ErrInvalidConfig)
	}
	limit := DefaultMaxRequests
	if rawMax != "" {
		parsed, err := strconv.Atoi(rawMax)
		if err != nil || parsed < 1 || parsed > 1000 {
			return "", 0, false, fmt.Errorf("%w: max requests must be between 1 and 1000", ErrInvalidConfig)
		}
		limit = parsed
	}
	return id, limit, true, nil
}

func processID() string {
	if value := strings.TrimSpace(runtimeoptions.Get("CHICHI_ACCEPTANCE_PROCESS_ID")); value != "" {
		if len(value) > 160 {
			value = value[:160]
		}
		return value
	}
	host, _ := os.Hostname()
	if host == "" {
		host = "unknown"
	}
	return fmt.Sprintf("%s:%d", host, os.Getpid())
}

func truncate(value string, max int) string {
	if len(value) <= max {
		return value
	}
	return value[:max]
}

// Reserve atomically consumes one unit before an external model-generation
// request is transmitted. If active and the limit is reached, no request may
// proceed and ErrExhausted is returned.
func Reserve(ctx context.Context, providerName, requestedModel, endpointClass string) (Reservation, error) {
	id, limit, active, err := loadConfig()
	if err != nil {
		return Reservation{}, err
	}
	if !active {
		return Reservation{}, nil
	}
	meta := RequestMetaFrom(ctx)
	providerName = truncate(strings.TrimSpace(providerName), 32)
	requestedModel = truncate(strings.TrimSpace(requestedModel), 191)
	endpointClass = truncate(strings.TrimSpace(endpointClass), 64)
	if endpointClass == "" {
		endpointClass = "generation"
	}
	now := time.Now().UTC()
	process := processID()
	reservation, err := db.TransactionValueWithAttempts(ctx, 3, func(ctx context.Context) (Reservation, error) {
		if _, err := db.Table("chichi_acceptance_model_budgets").InsertOrIgnore(ctx, db.Values{
			"budget_id": id, "max_requests": limit, "reserved_requests": 0,
			"created_at": now, "updated_at": now,
		}); err != nil {
			return Reservation{}, err
		}
		row, err := db.SelectOne[budgetRow](ctx, "select budget_id,max_requests,reserved_requests from chichi_acceptance_model_budgets where budget_id=?", id)
		if err != nil {
			return Reservation{}, err
		}
		if row.MaxRequests != limit {
			return Reservation{}, fmt.Errorf("%w: budget %q already uses a different limit", ErrInvalidConfig, id)
		}
		if row.ReservedRequests >= limit {
			return Reservation{}, fmt.Errorf("%w: budget %q reserved %d/%d", ErrExhausted, id, row.ReservedRequests, limit)
		}
		result, err := db.Exec(ctx, "update chichi_acceptance_model_budgets set reserved_requests=reserved_requests+1, updated_at=? where budget_id=? and reserved_requests<?", now, id, limit)
		if err != nil {
			return Reservation{}, err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return Reservation{}, err
		}
		if affected != 1 {
			return Reservation{}, fmt.Errorf("%w: budget %q reserved %d/%d", ErrExhausted, id, limit, limit)
		}
		sequence, err := db.SelectOne[int](ctx, "select reserved_requests from chichi_acceptance_model_budgets where budget_id=?", id)
		if err != nil {
			return Reservation{}, err
		}
		if sequence < 1 || sequence > limit {
			return Reservation{}, fmt.Errorf("%w: budget %q sequence out of range", ErrInvalidConfig, id)
		}
		ledgerID, err := db.Table("chichi_acceptance_model_requests").InsertGetID(ctx, db.Values{
			"budget_id": id, "sequence": sequence, "process_id": process,
			"provider": providerName, "requested_model": requestedModel, "endpoint_class": endpointClass,
			"is_retry": meta.Retry, "is_fallback": meta.Fallback, "reserved_at": now,
			"result_class": "reserved", "http_status": nil, "timed_out": false, "completed_at": nil,
		})
		if err != nil {
			return Reservation{}, err
		}
		return Reservation{Active: true, ID: ledgerID, BudgetID: id, Sequence: sequence, MaxRequests: limit}, nil
	})
	if err != nil {
		return Reservation{Active: true, BudgetID: id, MaxRequests: limit}, err
	}
	return reservation, nil
}

// Complete updates the reserved ledger row with non-secret outcome metadata.
// It never releases or decrements a reservation; failed updates leave the
// row as "reserved" and the unit remains consumed.
func Complete(ctx context.Context, reservation Reservation, resultClass string, httpStatus int, timedOut bool) error {
	if !reservation.Active || reservation.ID == 0 {
		return nil
	}
	if strings.TrimSpace(resultClass) == "" {
		resultClass = "completed"
	}
	resultClass = truncate(resultClass, 32)
	var status any
	if httpStatus > 0 {
		status = httpStatus
	}
	updateCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	_, err := db.Exec(updateCtx, "update chichi_acceptance_model_requests set result_class=?, http_status=?, timed_out=?, completed_at=? where id=? and budget_id=?",
		resultClass, status, timedOut, time.Now().UTC(), reservation.ID, reservation.BudgetID)
	return err
}

// Current returns the shared budget counter for diagnostics and tests.
func Current(ctx context.Context) (Status, error) {
	id, limit, active, err := loadConfig()
	if err != nil {
		return Status{}, err
	}
	if !active {
		return Status{Active: false}, nil
	}
	status := Status{Active: true, BudgetID: id, MaxRequests: limit, ProcessID: processID()}
	rows, err := db.Select[budgetRow](ctx, "select budget_id,max_requests,reserved_requests from chichi_acceptance_model_budgets where budget_id=?", id)
	if err != nil {
		return status, err
	}
	if len(rows) == 1 {
		status.MaxRequests = rows[0].MaxRequests
		status.Reserved = rows[0].ReservedRequests
	}
	status.Remaining = status.MaxRequests - status.Reserved
	if status.Remaining < 0 {
		status.Remaining = 0
	}
	return status, nil
}

// Exhausted reports whether the active acceptance budget has no remaining
// capacity. Inactive or unreadable guards return false; the provider-side
// reservation still fails closed before any network transmission.
func Exhausted(ctx context.Context) bool {
	status, err := Current(ctx)
	return err == nil && status.Active && status.Remaining <= 0
}
