package requests

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"app/services/agent"
	"app/services/booking"
	"app/services/gateways"
	"app/services/observability"
	"app/services/runtimeoptions"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
)

type Config struct {
	Enabled           bool
	Mode, URL, Token  string
	BookingEnabled    bool
	BookingProviderID string
}

type Scope struct {
	MessageID int64
	Scope     string
	Gateway   string
	Message   gateways.Message
}

type Row struct {
	ID                    string    `json:"id"`
	Scope                 string    `json:"-"`
	GatewayID             string    `db:"gateway_id" json:"gateway"`
	ReviewMessageID       int64     `json:"review_message_id"`
	ConfirmationMessageID *int64    `json:"-"`
	Kind                  string    `json:"kind"`
	Status                string    `json:"status"`
	CodeHash              string    `json:"-"`
	Details               string    `json:"-"`
	RouteHash             string    `json:"-"`
	ExternalID            *string   `db:"external_id" json:"external_id"`
	ExpiresAt             time.Time `json:"expires_at"`
}

type Line struct {
	SKU        string
	Name       string
	Kind       string
	Currency   string
	Quantity   int64
	PriceMinor *int64
}

type Details struct {
	Items          []Line
	Slot           *string
	Currency       string
	TotalMinor     *int64
	Code           string
	ServiceID      string   `json:"service_id,omitempty"`
	SlotEnd        *string  `json:"slot_end,omitempty"`
	PartySize      int      `json:"party_size,omitempty"`
	ProviderID     string   `json:"provider_id,omitempty"`
	AvailableSlots []string `json:"available_slots,omitempty"`
}

var command = regexp.MustCompile("(?i)^(CONFIRM|CANCEL) ([A-F0-9]{12})$")
var bookingScopePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func Command(text string) (string, string, bool) {
	m := command.FindStringSubmatch(strings.TrimSpace(text))
	if len(m) != 3 {
		return "", "", false
	}
	return strings.ToUpper(m[1]), strings.ToUpper(m[2]), true
}

func hash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func random(n int) (string, error) {
	b := make([]byte, n)
	_, e := rand.Read(b)
	return hex.EncodeToString(b), e
}

func (c Config) route() (string, error) {
	if !c.Enabled || (c.Mode != "local" && c.Mode != "http") {
		return "", errors.New("requests disabled")
	}
	if c.Mode == "http" {
		u, e := url.Parse(c.URL)
		if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
			return "", errors.New("invalid HTTPS request endpoint")
		}
	}
	return hash(c.Mode + "\x00" + c.URL), nil
}

func current(ctx context.Context, sku string) (agent.Offering, error) {
	return db.SelectOne[agent.Offering](ctx, "select sku,kind,name,category,description,price_minor,currency,stock from chichi_offerings where sku=? and published=?", sku, true)
}

func equalPrice(a, b *int64) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

func (c Config) Prepare(ctx context.Context, scope Scope, args agent.RequestArgs) (string, error) {
	route, e := c.route()
	if e != nil {
		return "", e
	}
	if args.Kind != "checkout" && args.Kind != "booking" && args.Kind != "quotation" || len(args.Items) == 0 || len(args.Items) > 5 {
		return "", errors.New("invalid request")
	}
	if args.Kind == "booking" {
		if args.Slot == nil {
			return "", errors.New("requested time required")
		}
		t, e := time.Parse(time.RFC3339, *args.Slot)
		if e != nil || !t.After(time.Now()) {
			return "", errors.New("future time with timezone required")
		}
	} else if args.Slot != nil {
		return "", errors.New("unexpected time")
	}
	d := Details{Slot: args.Slot}
	seen := map[string]bool{}
	var total int64
	for _, item := range args.Items {
		if item.Quantity < 1 || item.Quantity > 100 || seen[item.SKU] {
			return "", errors.New("invalid SKU or quantity")
		}
		seen[item.SKU] = true
		o, e := current(ctx, item.SKU)
		if e != nil {
			return "", errors.New("SKU not available")
		}
		if args.Kind == "booking" && o.Kind != "service" || args.Kind == "checkout" && (o.Kind != "product" || o.PriceMinor == nil || o.Stock == nil || *o.Stock < item.Quantity) {
			return "", errors.New("price, product or stock not verified")
		}
		if d.Currency != "" && d.Currency != o.Currency {
			return "", errors.New("mixed currency")
		}
		d.Currency = o.Currency
		d.Items = append(d.Items, Line{o.SKU, o.Name, o.Kind, o.Currency, item.Quantity, o.PriceMinor})
		if o.PriceMinor != nil {
			if *o.PriceMinor < 0 || *o.PriceMinor > (math.MaxInt64-total)/item.Quantity {
				return "", errors.New("amount overflow")
			}
			total += *o.PriceMinor * item.Quantity
		}
	}
	if args.Kind == "checkout" {
		d.TotalMinor = &total
	}
	if args.Kind == "booking" && c.BookingEnabled {
		existing, err := db.Select[Row](ctx, "select * from chichi_requests where review_message_id=? limit 2", scope.MessageID)
		if err != nil {
			return "", err
		}
		if len(existing) > 1 {
			return "", errors.New("ambiguous request review")
		}
		if len(existing) == 1 && existing[0].Status == "draft" && existing[0].Scope == scope.Scope && existing[0].ExpiresAt.After(time.Now()) {
			old, err := details(ctx, existing[0])
			if err != nil {
				return "", err
			}
			return review(existing[0].Kind, old), nil
		}
		message, err := c.prepareBookingAvailability(ctx, args, &d)
		if err != nil {
			return "", err
		}
		if message != "" {
			return message, nil
		}
	}
	var answer string
	e = db.Transaction(ctx, func(ctx context.Context) error {
		existing, e := db.Select[Row](ctx, "select * from chichi_requests where review_message_id=?", scope.MessageID)
		if e != nil {
			return e
		}
		if len(existing) > 0 {
			row := existing[0]
			if row.Status != "draft" || row.Scope != scope.Scope || row.ExpiresAt.Before(time.Now()) {
				return errors.New("review no longer active")
			}
			old, e := details(ctx, row)
			if e != nil {
				return e
			}
			answer = review(row.Kind, old)
			return nil
		}
		n, e := db.SelectOne[int64](ctx, "select count(*) from chichi_requests where scope=? and status in ('processing','unknown')", scope.Scope)
		if e != nil {
			return e
		}
		if n > 0 {
			return errors.New("earlier request needs reconciliation")
		}
		now := time.Now().UTC()
		if _, e = db.Exec(ctx, "update chichi_requests set status='superseded',updated_at=? where scope=? and status='draft'", now, scope.Scope); e != nil {
			return e
		}
		code, e := random(6)
		if e != nil {
			return e
		}
		d.Code = strings.ToUpper(code)
		id, e := random(16)
		if e != nil {
			return e
		}
		raw, e := json.Marshal(d)
		if e != nil {
			return e
		}
		sealed, e := crypt.EncryptString(ctx, string(raw))
		if e != nil {
			return e
		}
		_, e = db.Exec(ctx, "insert into chichi_requests (id,scope,gateway_id,review_message_id,kind,status,code_hash,details,route_hash,expires_at,created_at,updated_at) values (?,?,?,?,?,?,?,?,?,?,?,?)", id, scope.Scope, scope.Gateway, scope.MessageID, args.Kind, "draft", hash(d.Code), sealed, route, now.Add(15*time.Minute), now, now)
		if e == nil {
			answer = review(args.Kind, d)
		}
		return e
	})
	return answer, e
}

func (c Config) prepareBookingAvailability(ctx context.Context, args agent.RequestArgs, d *Details) (string, error) {
	serviceID := strings.TrimSpace(args.ServiceID)
	if serviceID == "" {
		if len(d.Items) != 1 {
			return "", errors.New("booking service_id required when multiple services are requested")
		}
		serviceID = d.Items[0].SKU
	}
	matchesRequested := false
	for _, line := range d.Items {
		if line.SKU == serviceID && line.Kind == "service" {
			matchesRequested = true
			break
		}
	}
	if !matchesRequested {
		return "", errors.New("booking service_id must match a requested service")
	}
	start, err := time.Parse(time.RFC3339, *d.Slot)
	if err != nil {
		return "", errors.New("requested time required")
	}
	requestedEnd := time.Time{}
	if args.SlotEnd != nil && strings.TrimSpace(*args.SlotEnd) != "" {
		parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(*args.SlotEnd))
		if err != nil || !parsed.After(start) || parsed.Sub(start) > 24*time.Hour {
			return "", errors.New("requested end time invalid")
		}
		requestedEnd = parsed
	}
	partySize := 0
	if args.PartySize != nil {
		partySize = *args.PartySize
	} else {
		for _, line := range d.Items {
			if line.Quantity < 1 || line.Quantity > 100 {
				return "", errors.New("invalid party size")
			}
			partySize += int(line.Quantity)
		}
	}
	if partySize < 1 || partySize > 100 {
		return "", errors.New("party size must be between 1 and 100")
	}
	registry, err := booking.LoadRegistry(ctx, "default")
	if err != nil {
		return "", errors.New("booking provider configuration unavailable")
	}
	preferred := strings.TrimSpace(args.ProviderID)
	if preferred == "" {
		preferred = strings.TrimSpace(c.BookingProviderID)
	}
	providerID, err := booking.SelectProvider(registry, preferred)
	if err != nil {
		if strings.Contains(err.Error(), "required") {
			return "", errors.New("booking provider is ambiguous; configure CHICHI_BOOKING_PROVIDER_ID or specify provider_id")
		}
		return "", errors.New("booking provider is not configured")
	}
	slots, err := booking.CheckAvailability(ctx, registry, providerID, booking.AvailabilityRequest{
		ServiceID: serviceID, DateFrom: start.Add(-12 * time.Hour), DateTo: start.Add(12 * time.Hour), PartySize: partySize,
	})
	if err != nil {
		return "", errors.New("booking availability check failed; no reservation was made")
	}
	available := []string{}
	matched := false
	matchedEnd := time.Time{}
	for _, slot := range slots {
		label := fmt.Sprintf("%s (%s to %s)", slot.ID, slot.StartAt.Format(time.RFC3339), slot.EndAt.Format(time.RFC3339))
		if len(available) < 10 {
			available = append(available, label)
		}
		if slot.StartAt.Equal(start) && (slot.Capacity == 0 || slot.Capacity >= partySize) &&
			(requestedEnd.IsZero() || slot.EndAt.Equal(requestedEnd)) {
			matched, matchedEnd = true, slot.EndAt
		}
	}
	if !matched {
		if len(available) == 0 {
			return "No availability was returned by the booking provider. No reservation was created.", nil
		}
		return "Requested time is not available from the booking provider. Available slots: " + strings.Join(available, "; ") + ". No reservation was created.", nil
	}
	endText := matchedEnd.Format(time.RFC3339)
	d.ServiceID = serviceID
	d.SlotEnd = &endText
	d.PartySize = partySize
	d.ProviderID = providerID
	d.AvailableSlots = available
	return "", nil
}

func details(ctx context.Context, row Row) (Details, error) {
	var d Details
	raw, e := crypt.DecryptString(ctx, row.Details)
	if e != nil {
		return d, e
	}
	e = json.Unmarshal([]byte(raw), &d)
	return d, e
}

func amount(v int64) string { return fmt.Sprintf("%d.%02d", v/100, v%100) }

func review(kind string, d Details) string {
	lines := []string{strings.ToUpper(kind) + " REQUEST REVIEW / TINJAUAN PERMINTAAN"}
	for _, i := range d.Items {
		p := "quote required"
		if i.PriceMinor != nil {
			p = i.Currency + " " + amount(*i.PriceMinor) + " / unit"
		}
		lines = append(lines, fmt.Sprintf("%s (%s) × %d — %s", i.Name, i.SKU, i.Quantity, p))
	}
	if d.TotalMinor != nil {
		lines = append(lines, "Item subtotal: "+d.Currency+" "+amount(*d.TotalMinor))
	}
	if d.Slot != nil {
		lines = append(lines, "Requested time: "+*d.Slot)
	}
	if d.ProviderID != "" {
		lines = append(lines, "Booking provider: "+d.ProviderID)
		if d.ServiceID != "" {
			lines = append(lines, "Service: "+d.ServiceID)
		}
		if d.PartySize > 0 {
			lines = append(lines, "Party size: "+strconv.Itoa(d.PartySize))
		}
		if len(d.AvailableSlots) > 0 {
			lines = append(lines, "Provider availability: "+strings.Join(d.AvailableSlots, "; "))
		}
	}
	lines = append(lines, "No payment, inventory reservation or confirmed appointment yet.")
	if d.ProviderID != "" {
		lines = append(lines, "Confirmation submits the reservation to the provider; it is confirmed only after the provider confirms.")
	}
	lines = append(lines, "Reply exactly / Balas persis: CONFIRM "+d.Code, "Cancel / Batal: CANCEL "+d.Code, "Expires in 15 minutes from creation.")
	return strings.Join(lines, "\n")
}

func receipt(row Row) string {
	status := row.Status
	switch status {
	case "received":
		status = "received for business review; not paid or guaranteed booked"
	case "processing", "unknown":
		status = "outcome uncertain; contact staff and do not repeat"
	case "confirmed":
		status = "confirmed by business system; payment not verified"
	case "rejected":
		status = "rejected by the booking provider; no reservation was created"
	case "failed":
		status = "not submitted; no reservation was confirmed"
	case "cancelled":
		status = "cancelled"
	case "expired":
		status = "expired"
	case "changed":
		status = "catalog or time changed; request a new review"
	}
	if row.Kind == "booking" && row.ExternalID != nil {
		switch row.Status {
		case "received":
			status = "submitted to booking provider; pending provider confirmation"
		case "confirmed":
			status = "booking confirmed by provider; payment not verified"
		}
	}
	message := "Request " + row.ID + ": " + status + "."
	if row.ExternalID != nil && strings.TrimSpace(*row.ExternalID) != "" {
		message += " Reference: " + strings.TrimSpace(*row.ExternalID) + "."
	}
	return message
}

func bookingScopeKey(scope string) string {
	if bookingScopePattern.MatchString(scope) {
		return scope
	}
	return hash(scope)[:32]
}

func recordBookingRequestOutcome(ctx context.Context, row Row, reservation booking.Reservation, runErr error, elapsed time.Duration) {
	workspace := "default"
	attributes := map[string]any{
		"request_id": row.ID, "gateway_id": row.GatewayID, "provider_id": reservation.ProviderID,
		"reservation_id": reservation.ID, "provider_ref": reservation.ProviderRef, "request_status": row.Status,
	}
	statusText, errorText := "completed", ""
	if runErr != nil {
		statusText, errorText = "failed", "booking request did not complete"
	}
	if runtimeoptions.Get("CHICHI_OPENTELEMETRY_ENABLED") == "true" {
		traceInfo, ok := observability.TraceContextFrom(ctx)
		if !ok {
			id, err := observability.NewID()
			if err == nil {
				traceInfo = observability.TraceContext{TraceID: id, RunID: row.ID, Workspace: workspace}
			}
		}
		if spanID, err := observability.NewID(); err == nil && traceInfo.TraceID != "" {
			now := time.Now().UTC()
			_ = observability.RecordTrace(ctx, observability.Trace{
				TraceID: traceInfo.TraceID, SpanID: spanID, ParentSpanID: traceInfo.ParentSpanID,
				RunID: traceInfo.RunID, Workspace: workspace, Kind: "tool_call", Name: "booking_reservation_create",
				Status: statusText, StartedAt: now.Add(-elapsed), EndedAt: now,
				DurationMS: elapsed.Milliseconds(), Attributes: attributes, Error: errorText,
			})
		}
	}
	outcome := "success"
	if runErr != nil {
		outcome = "failure"
	}
	resourceID := reservation.ID
	if resourceID == "" {
		resourceID = row.ID
	}
	_ = observability.RecordAudit(ctx, observability.AuditEvent{
		Workspace: workspace, Actor: "customer", Action: "booking.reservation.create",
		ResourceType: "booking", ResourceID: resourceID, Outcome: outcome,
		Details: map[string]any{
			"provider_id": reservation.ProviderID, "provider_ref": reservation.ProviderRef,
			"provider_status": reservation.Status, "request_id": row.ID, "request_status": row.Status,
		},
	})
}

func (c Config) recoverProviderBooking(ctx context.Context, row Row) (Row, bool) {
	if !c.BookingEnabled || row.Kind != "booking" || row.Status != "processing" {
		return row, false
	}
	d, err := details(ctx, row)
	if err != nil || d.ProviderID == "" {
		return row, false
	}
	reservation, found, err := booking.FindReservationByIdempotency(ctx, "default", d.ProviderID, row.ID)
	if err != nil || !found {
		return row, false
	}
	status := "received"
	if reservation.Status == "confirmed" {
		status = "confirmed"
	} else if reservation.Status == "cancelled" {
		status = "cancelled"
	}
	reference := reservation.ProviderRef
	if _, err := db.Exec(ctx, "update chichi_requests set status=?,external_id=?,updated_at=? where id=? and status='processing'", status, reference, time.Now().UTC(), row.ID); err != nil {
		return row, false
	}
	row.Status, row.ExternalID = status, &reference
	return row, true
}

// RecoverProviderBookings reconciles provider-backed requests left in the
// processing state when their local provider-confirmed reservation exists. It
// never calls the booking provider; unresolved rows remain for the generic
// unknown-state recovery and staff review.
func RecoverProviderBookings(ctx context.Context) error {
	rows, err := db.Select[struct {
		ID      string `db:"id"`
		Details string `db:"details"`
	}](ctx, "select id,details from chichi_requests where kind=? and status=? order by id limit 100", "booking", "processing")
	if err != nil {
		return err
	}
	for _, row := range rows {
		raw, err := crypt.DecryptString(ctx, row.Details)
		if err != nil {
			continue
		}
		var d Details
		if json.Unmarshal([]byte(raw), &d) != nil || d.ProviderID == "" {
			continue
		}
		reservation, found, err := booking.FindReservationByIdempotency(ctx, "default", d.ProviderID, row.ID)
		if err != nil {
			return err
		}
		if !found {
			continue
		}
		status := "received"
		switch reservation.Status {
		case "confirmed":
			status = "confirmed"
		case "cancelled":
			status = "cancelled"
		}
		reference := reservation.ProviderRef
		if _, err := db.Exec(ctx, "update chichi_requests set status=?,external_id=?,updated_at=? where id=? and status='processing'", status, reference, time.Now().UTC(), row.ID); err != nil {
			return err
		}
	}
	return nil
}

func (c Config) confirmProviderBooking(ctx context.Context, row Row, d Details) (string, error) {
	started := time.Now().UTC()
	registry, err := booking.LoadRegistry(ctx, "default")
	if err == nil {
		_, err = booking.SelectProvider(registry, d.ProviderID)
	}
	var reservation booking.Reservation
	if err == nil {
		start, startErr := time.Parse(time.RFC3339, *d.Slot)
		end, endErr := time.Parse(time.RFC3339, *d.SlotEnd)
		if startErr != nil || endErr != nil {
			err = errors.New("invalid stored booking time")
		} else {
			partySize := d.PartySize
			if partySize < 1 || partySize > 100 {
				partySize = 1
			}
			reservation, err = booking.CreateReservation(ctx, registry, d.ProviderID, booking.ReservationRequest{
				Workspace: "default", ProviderID: d.ProviderID, Scope: bookingScopeKey(row.Scope),
				ServiceID: d.ServiceID, SlotStart: start, SlotEnd: end,
				PartySize: partySize, IdempotencyKey: row.ID,
			})
		}
	}
	if err == nil {
		status := "received"
		if reservation.Status == "confirmed" {
			status = "confirmed"
		}
		reference := reservation.ProviderRef
		if _, updateErr := db.Exec(ctx, "update chichi_requests set status=?,external_id=?,updated_at=? where id=? and status='processing'", status, reference, time.Now().UTC(), row.ID); updateErr != nil {
			return "", updateErr
		}
		row.Status, row.ExternalID = status, &reference
		recordBookingRequestOutcome(ctx, row, reservation, nil, time.Since(started))
		return receipt(row), nil
	}
	status := "failed"
	var pe *booking.ProviderError
	if errors.As(err, &pe) {
		switch pe.Kind {
		case "rejected":
			status = "rejected"
		case "rate_limited":
			status = "failed"
		default:
			status = "unknown"
		}
	}
	if _, updateErr := db.Exec(ctx, "update chichi_requests set status=?,updated_at=? where id=? and status='processing'", status, time.Now().UTC(), row.ID); updateErr != nil {
		return "", updateErr
	}
	row.Status = status
	recordBookingRequestOutcome(ctx, row, booking.Reservation{ProviderID: d.ProviderID}, err, time.Since(started))
	return receipt(row), nil
}

func (c Config) Apply(ctx context.Context, s Scope, action, code string) (string, error) {
	route, e := c.route()
	if e != nil {
		return "Request processing is disabled.", nil
	}
	rows, e := db.Select[Row](ctx, "select * from chichi_requests where scope=? and code_hash=? limit 2", s.Scope, hash(code))
	if e != nil {
		return "", e
	}
	if len(rows) != 1 {
		return "No matching request in this conversation.", nil
	}
	row := rows[0]
	if row.Status != "draft" {
		if recovered, ok := c.recoverProviderBooking(ctx, row); ok {
			return receipt(recovered), nil
		}
		return receipt(row), nil
	}
	var delivered struct {
		Answer         *string
		Status         string
		RemoteChange   *string
		OutgoingChange *string
	}
	delivered, e = db.SelectOne[struct {
		Answer         *string
		Status         string
		RemoteChange   *string
		OutgoingChange *string
	}](ctx, "select answer,status,remote_change,outgoing_change from chichi_messages where id=? and scope=?", row.ReviewMessageID, s.Scope)
	if e != nil || delivered.Status != "sent" || delivered.Answer == nil || delivered.RemoteChange != nil || delivered.OutgoingChange != nil {
		return "Review not delivered.", nil
	}
	answer, e := crypt.DecryptString(ctx, *delivered.Answer)
	if e != nil {
		return "", e
	}
	if !strings.Contains(answer, "CONFIRM "+code) {
		return "Review not delivered.", nil
	}
	if !row.ExpiresAt.After(time.Now()) {
		_, e = db.Exec(ctx, "update chichi_requests set status='expired',updated_at=? where id=? and status='draft'", time.Now().UTC(), row.ID)
		return "Review expired.", e
	}
	if action == "CANCEL" {
		_, e = db.Exec(ctx, "update chichi_requests set status='cancelled',updated_at=? where id=? and status='draft'", time.Now().UTC(), row.ID)
		return "Request cancelled.", e
	}
	if action != "CONFIRM" || route != row.RouteHash {
		return "Request destination changed or invalid.", nil
	}
	d, e := details(ctx, row)
	if e != nil {
		return "", e
	}
	providerBooking := row.Kind == "booking" && d.ProviderID != ""
	if providerBooking && !c.BookingEnabled {
		return "Booking integration is disabled; no reservation was created.", nil
	}
	state := "received"
	if providerBooking || c.Mode == "http" {
		state = "processing"
	}
	changed, invalid := false, false
	e = db.Transaction(ctx, func(ctx context.Context) error {
		for _, line := range d.Items {
			o, e := current(ctx, line.SKU)
			if e != nil || o.Kind != line.Kind || o.Currency != line.Currency || !equalPrice(o.PriceMinor, line.PriceMinor) || row.Kind == "checkout" && (o.Stock == nil || *o.Stock < line.Quantity) {
				invalid = true
				break
			}
		}
		if d.Slot != nil {
			t, e := time.Parse(time.RFC3339, *d.Slot)
			if e != nil || !t.After(time.Now()) {
				invalid = true
			}
		}
		if providerBooking {
			if d.Slot == nil || d.SlotEnd == nil || d.ServiceID == "" {
				invalid = true
			} else if start, e1 := time.Parse(time.RFC3339, *d.Slot); e1 != nil {
				invalid = true
			} else if end, e2 := time.Parse(time.RFC3339, *d.SlotEnd); e2 != nil || !end.After(start) || end.Sub(start) > 24*time.Hour {
				invalid = true
			}
		}
		if invalid {
			_, e := db.Exec(ctx, "update chichi_requests set status='changed',updated_at=? where id=? and status='draft'", time.Now().UTC(), row.ID)
			return e
		}
		res, e := db.Exec(ctx, "update chichi_requests set status=?,confirmation_message_id=?,updated_at=? where id=? and status='draft'", state, s.MessageID, time.Now().UTC(), row.ID)
		if e != nil {
			return e
		}
		n, e := res.RowsAffected()
		changed = n == 1
		return e
	})
	if e != nil {
		return "", e
	}
	if invalid {
		return "Catalog or time changed. Please request a new review.", nil
	}
	if !changed {
		r, e := db.SelectOne[Row](ctx, "select * from chichi_requests where id=?", row.ID)
		return receipt(r), e
	}
	row.Status = state
	if providerBooking {
		return c.confirmProviderBooking(ctx, row, d)
	}
	if state == "processing" {
		d.Code = ""
		body, _ := json.Marshal(map[string]any{
			"request_id": row.ID, "kind": row.Kind, "gateway_id": s.Gateway,
			"account_id": s.Message.Account, "conversation_id": s.Message.Chat,
			"sender_id": s.Message.Sender, "details": d,
		})
		row.Status = "unknown"
		req, e := http.NewRequestWithContext(ctx, "POST", c.URL, bytes.NewReader(body))
		if e == nil {
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Idempotency-Key", row.ID)
			if c.Token != "" {
				req.Header.Set("Authorization", "Bearer "+c.Token)
			}
			client := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
				return errors.New("redirect denied")
			}}
			resp, e := client.Do(req)
			if e == nil {
				raw, e := io.ReadAll(io.LimitReader(resp.Body, 65537))
				resp.Body.Close()
				var response struct {
					Status    string
					RequestID string `json:"request_id"`
				}
				if e == nil && len(raw) <= 65536 && json.Unmarshal(raw, &response) == nil {
					if (resp.StatusCode == 200 || resp.StatusCode == 201) && (response.Status == "accepted" || response.Status == "confirmed") && gateways.ValidRemoteID(response.RequestID) {
						row.Status = "received"
						if response.Status == "confirmed" {
							row.Status = "confirmed"
						}
						row.ExternalID = &response.RequestID
					} else if (resp.StatusCode == 400 || resp.StatusCode == 422) && response.Status == "rejected" {
						row.Status = "rejected"
					}
				}
			}
		}
		if _, e = db.Exec(ctx, "update chichi_requests set status=?,external_id=?,updated_at=? where id=? and status='processing'", row.Status, row.ExternalID, time.Now().UTC(), row.ID); e != nil {
			return "", e
		}
	}
	return receipt(row), nil
}
