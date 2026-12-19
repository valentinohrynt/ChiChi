// Package booking provides a provider-neutral reservation contract with a
// bounded HTTP adapter, encrypted provider configuration and idempotent
// reservation persistence. Provider reports decide whether a booking is
// pending or confirmed.
package booking

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
)

var (
	idPattern          = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
	refPattern         = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,191}$`)
	idempotencyPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)
	servicePattern     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)
	scopePattern       = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
)

// ProviderError classifies provider failures without exposing credentials.
// Mutating calls that may have reached the provider return outcome_unknown
// (non-retryable) so callers never create an unintended duplicate reservation.
type ProviderError struct {
	Kind      string
	Retryable bool
	Status    int
	Message   string
	Cause     error
}

func (e *ProviderError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return e.Message
	}
	return e.Kind
}

func (e *ProviderError) Unwrap() error { return e.Cause }

func providerFailure(kind string, retryable bool, status int, message string, cause error) error {
	return &ProviderError{Kind: kind, Retryable: retryable, Status: status, Message: message, Cause: cause}
}

func runBookingLock(ctx context.Context, name string, ttl, wait time.Duration, fn func(context.Context) error) error {
	err := cache.Lock(name, ttl).BlockRun(ctx, wait, fn)
	if err == nil {
		return nil
	}
	var timeout *cache.LockTimeoutError
	if errors.As(err, &timeout) {
		return errors.New("booking operation busy")
	}
	return err
}

type Slot struct {
	ID       string    `json:"id"`
	StartAt  time.Time `json:"start_at"`
	EndAt    time.Time `json:"end_at"`
	Capacity int       `json:"capacity,omitempty"`
}

type AvailabilityRequest struct {
	ServiceID string    `json:"service_id"`
	DateFrom  time.Time `json:"date_from"`
	DateTo    time.Time `json:"date_to"`
	PartySize int       `json:"party_size"`
}

func (r AvailabilityRequest) Validate() error {
	if !servicePattern.MatchString(r.ServiceID) || r.DateFrom.IsZero() || r.DateTo.IsZero() || !r.DateTo.After(r.DateFrom) || r.DateTo.Sub(r.DateFrom) > 31*24*time.Hour || r.PartySize < 1 || r.PartySize > 100 {
		return errors.New("invalid availability request")
	}
	return nil
}

type ReservationRequest struct {
	Workspace      string    `json:"workspace,omitempty"`
	ProviderID     string    `json:"-"`
	Scope          string    `json:"customer_scope"`
	ServiceID      string    `json:"service_id"`
	SlotStart      time.Time `json:"slot_start"`
	SlotEnd        time.Time `json:"slot_end"`
	PartySize      int       `json:"party_size"`
	IdempotencyKey string    `json:"idempotency_key"`
}

func (r ReservationRequest) Validate() error {
	if r.Scope != "" && !scopePattern.MatchString(r.Scope) {
		return errors.New("invalid customer scope")
	}
	if !servicePattern.MatchString(r.ServiceID) || r.SlotStart.IsZero() || r.SlotEnd.IsZero() || !r.SlotEnd.After(r.SlotStart) || r.SlotEnd.Sub(r.SlotStart) > 24*time.Hour || r.PartySize < 1 || r.PartySize > 100 || !idempotencyPattern.MatchString(r.IdempotencyKey) {
		return errors.New("invalid reservation request")
	}
	return nil
}

type Reservation struct {
	ID             string    `json:"id"`
	Workspace      string    `json:"workspace"`
	ProviderID     string    `json:"provider_id"`
	ProviderRef    string    `json:"provider_ref,omitempty"`
	Scope          string    `json:"customer_scope,omitempty"`
	ServiceID      string    `json:"service_id"`
	SlotStart      time.Time `json:"slot_start"`
	SlotEnd        time.Time `json:"slot_end"`
	PartySize      int       `json:"party_size"`
	Status         string    `json:"status"`
	IdempotencyKey string    `json:"idempotency_key"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func validReservationStatus(status string) bool {
	return status == "pending" || status == "confirmed"
}

type CancelRequest struct {
	ID             string `json:"-"`
	IdempotencyKey string `json:"idempotency_key"`
}

type RescheduleRequest struct {
	ID             string    `json:"-"`
	SlotStart      time.Time `json:"slot_start"`
	SlotEnd        time.Time `json:"slot_end"`
	IdempotencyKey string    `json:"idempotency_key"`
}

type Provider interface {
	ID() string
	CheckAvailability(ctx context.Context, request AvailabilityRequest) ([]Slot, error)
	CreateReservation(ctx context.Context, request ReservationRequest) (Reservation, error)
	CancelReservation(ctx context.Context, reservation Reservation, request CancelRequest) (Reservation, error)
	RescheduleReservation(ctx context.Context, reservation Reservation, request RescheduleRequest) (Reservation, error)
}

type Config struct {
	ID        string            `json:"id"`
	Workspace string            `json:"workspace,omitempty"`
	Name      string            `json:"name"`
	BaseURL   string            `json:"base_url"`
	APIKey    string            `json:"api_key,omitempty"`
	HasKey    bool              `json:"has_key,omitempty"`
	Enabled   bool              `json:"enabled"`
	TimeoutMS int               `json:"timeout_ms,omitempty"`
	Revision  string            `json:"revision,omitempty"`
	Transport http.RoundTripper `json:"-"`
}

func (c Config) Validate() error {
	if !idPattern.MatchString(c.ID) || strings.TrimSpace(c.Name) == "" || len(c.Name) > 120 || len(c.APIKey) > 2048 {
		return errors.New("invalid booking provider configuration")
	}
	if c.Workspace == "" {
		c.Workspace = "default"
	}
	if len(c.Workspace) > 64 || c.TimeoutMS < 0 || c.TimeoutMS > 60000 {
		return errors.New("invalid booking provider limits")
	}
	if c.TimeoutMS == 0 {
		c.TimeoutMS = 15000
	}
	if len(c.BaseURL) == 0 || len(c.BaseURL) > 2048 {
		return errors.New("booking provider base URL required")
	}
	u, err := url.Parse(strings.TrimSpace(c.BaseURL))
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("invalid booking provider base URL")
	}
	local := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"
	if u.Scheme != "https" && !(u.Scheme == "http" && local) {
		return errors.New("booking provider must use HTTPS (HTTP only for localhost)")
	}
	return nil
}

func (c Config) Public() Config {
	c.HasKey = c.APIKey != ""
	c.APIKey = ""
	return c
}

type httpProvider struct {
	cfg  Config
	base string
}

func NewHTTPProvider(cfg Config) (Provider, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &httpProvider{cfg: cfg, base: strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")}, nil
}

func (p *httpProvider) ID() string { return p.cfg.ID }

func (p *httpProvider) do(ctx context.Context, method, path, idempotencyKey string, body any, out any, mutation bool) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return errors.New("invalid booking provider request")
		}
		reader = bytes.NewReader(raw)
	}
	callCtx, cancel := context.WithTimeout(ctx, time.Duration(p.cfg.TimeoutMS)*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(callCtx, method, p.base+path, reader)
	if err != nil {
		return errors.New("invalid booking provider request")
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if p.cfg.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.cfg.APIKey)
	}
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	client := &http.Client{Timeout: time.Duration(p.cfg.TimeoutMS) * time.Millisecond, Transport: p.cfg.Transport, CheckRedirect: func(*http.Request, []*http.Request) error {
		return errors.New("booking provider redirects denied")
	}}
	res, err := client.Do(req)
	if err != nil {
		if mutation {
			return providerFailure("outcome_unknown", false, 0, "booking provider outcome unknown", err)
		}
		if errors.Is(callCtx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
			return providerFailure("timeout", true, 0, "booking provider timed out", err)
		}
		return providerFailure("unavailable", true, 0, "booking provider unavailable", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 256*1024+1))
	if err != nil || len(raw) > 256*1024 {
		if mutation {
			return providerFailure("outcome_unknown", false, res.StatusCode, "booking provider response could not be read", err)
		}
		return providerFailure("invalid_response", false, res.StatusCode, "booking provider response invalid", err)
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		if mutation {
			switch {
			case res.StatusCode == http.StatusTooManyRequests:
				return providerFailure("rate_limited", true, res.StatusCode, "booking provider rate limited request", nil)
			case res.StatusCode == http.StatusRequestTimeout || res.StatusCode >= 500:
				return providerFailure("outcome_unknown", false, res.StatusCode, "booking provider did not confirm request outcome", nil)
			default:
				return providerFailure("rejected", false, res.StatusCode, "booking provider rejected request", nil)
			}
		}
		if res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500 {
			return providerFailure("unavailable", true, res.StatusCode, "booking provider temporarily unavailable", nil)
		}
		return providerFailure("rejected", false, res.StatusCode, "booking provider rejected request", nil)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		if mutation {
			return providerFailure("outcome_unknown", false, res.StatusCode, "booking provider returned an unreadable response", err)
		}
		return providerFailure("invalid_response", false, res.StatusCode, "booking provider returned invalid JSON", err)
	}
	return nil
}

func (p *httpProvider) CheckAvailability(ctx context.Context, request AvailabilityRequest) ([]Slot, error) {
	if err := request.Validate(); err != nil {
		return nil, err
	}
	var response struct {
		Slots []Slot `json:"slots"`
	}
	if err := p.do(ctx, http.MethodPost, "/availability", "", request, &response, false); err != nil {
		return nil, err
	}
	if len(response.Slots) > 100 {
		return nil, providerFailure("invalid_response", false, 0, "too many booking slots", nil)
	}
	out := make([]Slot, 0, len(response.Slots))
	for _, slot := range response.Slots {
		if !refPattern.MatchString(slot.ID) || slot.StartAt.IsZero() || slot.EndAt.IsZero() || !slot.EndAt.After(slot.StartAt) || slot.EndAt.Sub(slot.StartAt) > 24*time.Hour || slot.Capacity < 0 || slot.Capacity > 10000 {
			return nil, providerFailure("invalid_response", false, 0, "invalid booking slot", nil)
		}
		out = append(out, slot)
	}
	return out, nil
}

func (p *httpProvider) CreateReservation(ctx context.Context, request ReservationRequest) (Reservation, error) {
	if err := request.Validate(); err != nil {
		return Reservation{}, err
	}
	var response struct {
		ID          string    `json:"id"`
		ProviderRef string    `json:"provider_ref"`
		Status      string    `json:"status"`
		SlotStart   time.Time `json:"slot_start,omitempty"`
		SlotEnd     time.Time `json:"slot_end,omitempty"`
	}
	if err := p.do(ctx, http.MethodPost, "/reservations", request.IdempotencyKey, map[string]any{
		"service_id": request.ServiceID, "slot_start": request.SlotStart, "slot_end": request.SlotEnd,
		"party_size": request.PartySize, "customer_scope": request.Scope,
	}, &response, true); err != nil {
		return Reservation{}, err
	}
	reference := response.ProviderRef
	if reference == "" {
		reference = response.ID
	}
	if !refPattern.MatchString(reference) || !validReservationStatus(response.Status) {
		return Reservation{}, providerFailure("invalid_response", false, 0, "booking provider returned invalid reservation state", nil)
	}
	start, end := request.SlotStart, request.SlotEnd
	if !response.SlotStart.IsZero() {
		start = response.SlotStart
	}
	if !response.SlotEnd.IsZero() {
		end = response.SlotEnd
	}
	if !end.After(start) {
		return Reservation{}, providerFailure("invalid_response", false, 0, "booking provider returned invalid slot times", nil)
	}
	return Reservation{ProviderRef: reference, Status: response.Status, SlotStart: start, SlotEnd: end}, nil
}

func (p *httpProvider) CancelReservation(ctx context.Context, reservation Reservation, request CancelRequest) (Reservation, error) {
	if !refPattern.MatchString(reservation.ProviderRef) || !idempotencyPattern.MatchString(request.IdempotencyKey) {
		return Reservation{}, errors.New("invalid booking cancellation")
	}
	var response struct {
		Status string `json:"status"`
	}
	if err := p.do(ctx, http.MethodPost, "/reservations/"+url.PathEscape(reservation.ProviderRef)+"/cancel", request.IdempotencyKey, map[string]any{}, &response, true); err != nil {
		return Reservation{}, err
	}
	if response.Status != "cancelled" {
		return Reservation{}, providerFailure("invalid_response", false, 0, "booking provider did not confirm cancellation", nil)
	}
	reservation.Status = "cancelled"
	return reservation, nil
}

func (p *httpProvider) RescheduleReservation(ctx context.Context, reservation Reservation, request RescheduleRequest) (Reservation, error) {
	if !refPattern.MatchString(reservation.ProviderRef) || request.SlotStart.IsZero() || request.SlotEnd.IsZero() || !request.SlotEnd.After(request.SlotStart) || !idempotencyPattern.MatchString(request.IdempotencyKey) {
		return Reservation{}, errors.New("invalid booking reschedule")
	}
	var response struct {
		Status    string    `json:"status"`
		SlotStart time.Time `json:"slot_start,omitempty"`
		SlotEnd   time.Time `json:"slot_end,omitempty"`
	}
	if err := p.do(ctx, http.MethodPost, "/reservations/"+url.PathEscape(reservation.ProviderRef)+"/reschedule", request.IdempotencyKey, map[string]any{
		"slot_start": request.SlotStart, "slot_end": request.SlotEnd,
	}, &response, true); err != nil {
		return Reservation{}, err
	}
	if !validReservationStatus(response.Status) {
		return Reservation{}, providerFailure("invalid_response", false, 0, "booking provider returned invalid reschedule state", nil)
	}
	reservation.Status = response.Status
	reservation.SlotStart, reservation.SlotEnd = request.SlotStart, request.SlotEnd
	if !response.SlotStart.IsZero() {
		reservation.SlotStart = response.SlotStart
	}
	if !response.SlotEnd.IsZero() {
		reservation.SlotEnd = response.SlotEnd
	}
	if !reservation.SlotEnd.After(reservation.SlotStart) {
		return Reservation{}, providerFailure("invalid_response", false, 0, "booking provider returned invalid rescheduled slot", nil)
	}
	return reservation, nil
}

type Registry struct {
	mu        sync.RWMutex
	providers map[string]Provider
	workspace string
}

func NewRegistry() *Registry { return &Registry{providers: map[string]Provider{}} }

func newWorkspaceRegistry(workspace string) *Registry {
	return &Registry{providers: map[string]Provider{}, workspace: workspace}
}

func (r *Registry) Register(provider Provider) error {
	if provider == nil || !idPattern.MatchString(provider.ID()) {
		return errors.New("invalid booking provider")
	}
	r.mu.Lock()
	r.providers[provider.ID()] = provider
	r.mu.Unlock()
	return nil
}

func (r *Registry) Get(id string) (Provider, error) {
	r.mu.RLock()
	provider, ok := r.providers[id]
	r.mu.RUnlock()
	if !ok {
		return nil, errors.New("booking provider not configured")
	}
	return provider, nil
}

// IDs returns the enabled provider IDs in deterministic order.
func (r *Registry) IDs() []string {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	ids := make([]string, 0, len(r.providers))
	for id := range r.providers {
		ids = append(ids, id)
	}
	r.mu.RUnlock()
	sort.Strings(ids)
	return ids
}

func (r *Registry) ownsWorkspace(workspace string) bool {
	return r != nil && (r.workspace == "" || r.workspace == workspace)
}

// SelectProvider returns the explicitly requested provider or the only
// configured provider in the workspace. Ambiguous selections fail rather than
// silently choosing a provider.
func SelectProvider(registry *Registry, preferred string) (string, error) {
	if registry == nil {
		return "", errors.New("booking registry required")
	}
	preferred = strings.TrimSpace(preferred)
	if preferred != "" {
		if !idPattern.MatchString(preferred) {
			return "", errors.New("invalid booking provider ID")
		}
		if _, err := registry.Get(preferred); err != nil {
			return "", errors.New("booking provider not configured")
		}
		return preferred, nil
	}
	ids := registry.IDs()
	if len(ids) == 0 {
		return "", errors.New("booking provider not configured")
	}
	if len(ids) > 1 {
		return "", errors.New("booking provider_id required when multiple providers are configured")
	}
	return ids[0], nil
}

type providerRow struct {
	ID         string `db:"id"`
	Workspace  string `db:"workspace"`
	Ciphertext string `db:"ciphertext"`
	Revision   string `db:"revision"`
	Enabled    bool   `db:"enabled"`
}

func randomID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func SaveProvider(ctx context.Context, cfg Config, expectedRevision string) error {
	if cfg.Workspace == "" {
		cfg.Workspace = "default"
	}
	acquired, err := cache.Lock("chichi:booking:providers", 20*time.Second).Run(ctx, func(ctx context.Context) error {
		rows, err := db.Select[providerRow](ctx, "select id,workspace,ciphertext,revision,enabled from chichi_booking_providers where workspace=? and id=?", cfg.Workspace, cfg.ID)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			if expectedRevision != "" {
				return errors.New("stale booking provider revision")
			}
			count, err := db.SelectOne[int64](ctx, "select count(*) from chichi_booking_providers where workspace=?", cfg.Workspace)
			if err != nil || count >= 16 {
				return errors.New("booking provider limit reached")
			}
		} else {
			if rows[0].Revision != expectedRevision {
				return errors.New("stale booking provider revision")
			}
			raw, err := crypt.DecryptString(ctx, rows[0].Ciphertext)
			if err != nil {
				return err
			}
			var existing Config
			if err := json.Unmarshal([]byte(raw), &existing); err != nil {
				return errors.New("booking provider configuration corrupted")
			}
			if cfg.APIKey == "" && existing.APIKey != "" && existing.BaseURL == cfg.BaseURL {
				cfg.APIKey = existing.APIKey
			}
		}
		cfg.Revision = ""
		if err := cfg.Validate(); err != nil {
			return err
		}
		raw, err := json.Marshal(cfg)
		if err != nil {
			return err
		}
		sealed, err := crypt.EncryptString(ctx, string(raw))
		if err != nil {
			return err
		}
		next, err := randomID()
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		if len(rows) == 0 {
			_, err = db.Exec(ctx, "insert into chichi_booking_providers (id,workspace,ciphertext,revision,enabled,created_at,updated_at) values (?,?,?,?,?,?,?)", cfg.ID, cfg.Workspace, sealed, next, cfg.Enabled, now, now)
			return err
		}
		_, err = db.Exec(ctx, "update chichi_booking_providers set ciphertext=?,revision=?,enabled=?,updated_at=? where workspace=? and id=? and revision=?", sealed, next, cfg.Enabled, now, cfg.Workspace, cfg.ID, expectedRevision)
		return err
	})
	if err != nil {
		return err
	}
	if !acquired {
		return errors.New("booking provider store busy")
	}
	return nil
}

func ListProviders(ctx context.Context, workspace string) ([]Config, error) {
	if workspace == "" {
		workspace = "default"
	}
	rows, err := db.Select[providerRow](ctx, "select id,workspace,ciphertext,revision,enabled from chichi_booking_providers where workspace=? order by id limit 16", workspace)
	if err != nil {
		return nil, err
	}
	out := make([]Config, 0, len(rows))
	for _, row := range rows {
		raw, err := crypt.DecryptString(ctx, row.Ciphertext)
		if err != nil {
			return nil, err
		}
		var cfg Config
		if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
			return nil, errors.New("booking provider configuration corrupted")
		}
		cfg.ID, cfg.Workspace, cfg.Revision, cfg.Enabled = row.ID, row.Workspace, row.Revision, row.Enabled
		out = append(out, cfg.Public())
	}
	return out, nil
}

func LoadRegistry(ctx context.Context, workspace string) (*Registry, error) {
	if workspace == "" {
		workspace = "default"
	}
	rows, err := db.Select[providerRow](ctx, "select id,workspace,ciphertext,revision,enabled from chichi_booking_providers where workspace=? order by id limit 16", workspace)
	if err != nil {
		return nil, err
	}
	registry := newWorkspaceRegistry(workspace)
	for _, row := range rows {
		raw, err := crypt.DecryptString(ctx, row.Ciphertext)
		if err != nil {
			return nil, err
		}
		var cfg Config
		if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
			return nil, errors.New("booking provider configuration corrupted")
		}
		cfg.ID, cfg.Workspace, cfg.Revision, cfg.Enabled = row.ID, row.Workspace, row.Revision, row.Enabled
		if !cfg.Enabled {
			continue
		}
		provider, err := NewHTTPProvider(cfg)
		if err != nil {
			return nil, err
		}
		if err := registry.Register(provider); err != nil {
			return nil, err
		}
	}
	return registry, nil
}

type bookingRow struct {
	ID         string    `db:"id"`
	Workspace  string    `db:"workspace"`
	ProviderID string    `db:"provider_id"`
	Ciphertext string    `db:"ciphertext"`
	Scope      string    `db:"scope"`
	Status     string    `db:"status"`
	CreatedAt  time.Time `db:"created_at"`
	UpdatedAt  time.Time `db:"updated_at"`
}

func saveBooking(ctx context.Context, reservation Reservation) error {
	raw, err := json.Marshal(reservation)
	if err != nil || len(raw) > 64*1024 {
		return errors.New("booking record too large")
	}
	sealed, err := crypt.EncryptString(ctx, string(raw))
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if reservation.ID == "" {
		return errors.New("booking ID required")
	}
	if reservation.CreatedAt.IsZero() {
		reservation.CreatedAt = now
	}
	reservation.UpdatedAt = now
	raw, _ = json.Marshal(reservation)
	sealed, _ = crypt.EncryptString(ctx, string(raw))
	exists, err := db.SelectOne[int64](ctx, "select count(*) from chichi_bookings where id=?", reservation.ID)
	if err != nil {
		return err
	}
	if exists == 0 {
		_, err = db.Exec(ctx, "insert into chichi_bookings (id,workspace,provider_id,provider_ref,scope,service_id,status,idempotency_key,ciphertext,slot_start,slot_end,created_at,updated_at) values (?,?,?,?,?,?,?,?,?,?,?,?,?)",
			reservation.ID, reservation.Workspace, reservation.ProviderID, reservation.ProviderRef, reservation.Scope,
			reservation.ServiceID, reservation.Status, reservation.IdempotencyKey, sealed, reservation.SlotStart, reservation.SlotEnd, reservation.CreatedAt, reservation.UpdatedAt)
		return err
	}
	_, err = db.Exec(ctx, "update chichi_bookings set provider_ref=?,status=?,ciphertext=?,slot_start=?,slot_end=?,updated_at=? where id=? and workspace=?",
		reservation.ProviderRef, reservation.Status, sealed, reservation.SlotStart, reservation.SlotEnd, reservation.UpdatedAt, reservation.ID, reservation.Workspace)
	return err
}

func getBooking(ctx context.Context, workspace, id string) (Reservation, error) {
	rows, err := db.Select[bookingRow](ctx, "select id,workspace,provider_id,ciphertext,scope,status,created_at,updated_at from chichi_bookings where workspace=? and id=?", workspace, id)
	if err != nil {
		return Reservation{}, err
	}
	if len(rows) != 1 {
		return Reservation{}, errors.New("booking not found")
	}
	raw, err := crypt.DecryptString(ctx, rows[0].Ciphertext)
	if err != nil {
		return Reservation{}, errors.New("booking record corrupted")
	}
	var reservation Reservation
	if err := json.Unmarshal([]byte(raw), &reservation); err != nil {
		return Reservation{}, errors.New("booking record corrupted")
	}
	return reservation, nil
}

// GetReservation loads one provider-confirmed or pending reservation scoped to
// the caller's workspace.
func GetReservation(ctx context.Context, workspace, id string) (Reservation, error) {
	if workspace == "" {
		workspace = "default"
	}
	if !idPattern.MatchString(id) {
		return Reservation{}, errors.New("invalid reservation ID")
	}
	return getBooking(ctx, workspace, id)
}

func CheckAvailability(ctx context.Context, registry *Registry, providerID string, request AvailabilityRequest) ([]Slot, error) {
	if registry == nil {
		return nil, errors.New("booking registry required")
	}
	provider, err := registry.Get(providerID)
	if err != nil {
		return nil, err
	}
	return provider.CheckAvailability(ctx, request)
}

// FindReservationByIdempotency checks only local persisted state. It never
// calls the provider, which makes it safe for crash recovery before deciding
// whether an uncertain reservation should be reconciled by staff.
func FindReservationByIdempotency(ctx context.Context, workspace, providerID, key string) (Reservation, bool, error) {
	if workspace == "" {
		workspace = "default"
	}
	if !idPattern.MatchString(providerID) || !idempotencyPattern.MatchString(key) {
		return Reservation{}, false, errors.New("invalid booking idempotency lookup")
	}
	rows, err := db.Select[bookingRow](ctx, "select id,workspace,provider_id,ciphertext,scope,status,created_at,updated_at from chichi_bookings where workspace=? and provider_id=? and idempotency_key=? limit 1", workspace, providerID, key)
	if err != nil {
		return Reservation{}, false, err
	}
	if len(rows) == 0 {
		return Reservation{}, false, nil
	}
	reservation, err := getBooking(ctx, workspace, rows[0].ID)
	if err != nil {
		return Reservation{}, false, err
	}
	return reservation, true, nil
}

func CreateReservation(ctx context.Context, registry *Registry, providerID string, request ReservationRequest) (Reservation, error) {
	var out Reservation
	if registry == nil {
		return out, errors.New("booking registry required")
	}
	if request.Workspace == "" {
		request.Workspace = "default"
	}
	if len(request.Workspace) > 64 || !idPattern.MatchString(providerID) || request.Validate() != nil || !registry.ownsWorkspace(request.Workspace) {
		return out, errors.New("invalid booking request")
	}
	provider, err := registry.Get(providerID)
	if err != nil {
		return out, err
	}
	err = runBookingLock(ctx, "chichi:booking:"+request.Workspace+":"+providerID+":"+request.IdempotencyKey, 45*time.Second, 15*time.Second, func(ctx context.Context) error {
		rows, err := db.Select[bookingRow](ctx, "select id,workspace,provider_id,ciphertext,scope,status,created_at,updated_at from chichi_bookings where workspace=? and provider_id=? and idempotency_key=?", request.Workspace, providerID, request.IdempotencyKey)
		if err != nil {
			return err
		}
		if len(rows) == 1 {
			existing, err := getBooking(ctx, request.Workspace, rows[0].ID)
			if err != nil {
				return err
			}
			if existing.ServiceID != request.ServiceID || existing.PartySize != request.PartySize || !existing.SlotStart.Equal(request.SlotStart) || !existing.SlotEnd.Equal(request.SlotEnd) || existing.Scope != request.Scope {
				return errors.New("booking idempotency key reused with different parameters")
			}
			out = existing
			return nil
		}
		created, err := provider.CreateReservation(ctx, request)
		if err != nil {
			return err
		}
		if !refPattern.MatchString(created.ProviderRef) || !validReservationStatus(created.Status) || !created.SlotEnd.After(created.SlotStart) {
			return errors.New("booking provider returned invalid reservation")
		}
		id, err := randomID()
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		out = Reservation{
			ID: id, Workspace: request.Workspace, ProviderID: providerID, ProviderRef: created.ProviderRef,
			Scope: request.Scope, ServiceID: request.ServiceID, SlotStart: created.SlotStart, SlotEnd: created.SlotEnd,
			PartySize: request.PartySize, Status: created.Status, IdempotencyKey: request.IdempotencyKey,
			CreatedAt: now, UpdatedAt: now,
		}
		return saveBooking(ctx, out)
	})
	if err != nil {
		return out, err
	}
	return out, nil
}

func CancelReservation(ctx context.Context, registry *Registry, workspace, id string, request CancelRequest) (Reservation, error) {
	if registry == nil || !idempotencyPattern.MatchString(request.IdempotencyKey) {
		return Reservation{}, errors.New("invalid booking cancellation")
	}
	if workspace == "" {
		workspace = "default"
	}
	if !registry.ownsWorkspace(workspace) || !idPattern.MatchString(id) {
		return Reservation{}, errors.New("booking workspace mismatch")
	}
	var out Reservation
	err := runBookingLock(ctx, "chichi:booking:record:"+workspace+":"+id, 45*time.Second, 15*time.Second, func(ctx context.Context) error {
		reservation, err := getBooking(ctx, workspace, id)
		if err != nil {
			return err
		}
		if reservation.Status == "cancelled" {
			out = reservation
			return nil
		}
		if reservation.Status != "pending" && reservation.Status != "confirmed" {
			return errors.New("booking cannot be cancelled in its current state")
		}
		provider, err := registry.Get(reservation.ProviderID)
		if err != nil {
			return err
		}
		updated, err := provider.CancelReservation(ctx, reservation, request)
		if err != nil {
			return err
		}
		if updated.Status != "cancelled" {
			return errors.New("booking provider did not confirm cancellation")
		}
		reservation.Status = "cancelled"
		out = reservation
		return saveBooking(ctx, reservation)
	})
	if err != nil {
		return out, err
	}
	return out, nil
}

func RescheduleReservation(ctx context.Context, registry *Registry, workspace, id string, request RescheduleRequest) (Reservation, error) {
	if registry == nil || request.SlotStart.IsZero() || request.SlotEnd.IsZero() || !request.SlotEnd.After(request.SlotStart) || !idempotencyPattern.MatchString(request.IdempotencyKey) {
		return Reservation{}, errors.New("invalid booking reschedule")
	}
	if workspace == "" {
		workspace = "default"
	}
	if !registry.ownsWorkspace(workspace) || !idPattern.MatchString(id) {
		return Reservation{}, errors.New("booking workspace mismatch")
	}
	var out Reservation
	err := runBookingLock(ctx, "chichi:booking:record:"+workspace+":"+id, 45*time.Second, 15*time.Second, func(ctx context.Context) error {
		reservation, err := getBooking(ctx, workspace, id)
		if err != nil {
			return err
		}
		if reservation.Status != "pending" && reservation.Status != "confirmed" {
			return errors.New("booking cannot be rescheduled in its current state")
		}
		provider, err := registry.Get(reservation.ProviderID)
		if err != nil {
			return err
		}
		updated, err := provider.RescheduleReservation(ctx, reservation, request)
		if err != nil {
			return err
		}
		if !validReservationStatus(updated.Status) || !updated.SlotEnd.After(updated.SlotStart) {
			return errors.New("booking provider returned invalid reschedule")
		}
		reservation.Status, reservation.SlotStart, reservation.SlotEnd = updated.Status, updated.SlotStart, updated.SlotEnd
		out = reservation
		return saveBooking(ctx, reservation)
	})
	if err != nil {
		return out, err
	}
	return out, nil
}

func ListReservations(ctx context.Context, workspace, scope string, limit int) ([]Reservation, error) {
	if workspace == "" {
		workspace = "default"
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	query := "select id,workspace,provider_id,ciphertext,scope,status,created_at,updated_at from chichi_bookings where workspace=?"
	args := []any{workspace}
	if scope != "" {
		if !scopePattern.MatchString(scope) {
			return nil, errors.New("invalid booking scope")
		}
		query += " and scope=?"
		args = append(args, scope)
	}
	query += " order by created_at desc,id desc limit ?"
	args = append(args, limit)
	rows, err := db.Select[bookingRow](ctx, query, args...)
	if err != nil {
		return nil, err
	}
	out := make([]Reservation, 0, len(rows))
	for _, row := range rows {
		reservation, err := getBooking(ctx, workspace, row.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, reservation)
	}
	return out, nil
}
