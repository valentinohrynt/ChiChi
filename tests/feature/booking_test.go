package feature_test

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"app/services/booking"
	"app/services/observability"
	"app/tests"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
)

func adminBasic(username, password string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(username+":"+password))
}

func TestBookingAdminDisabledByDefault(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"CHICHI_ADMIN_USERNAME": "admin", "CHICHI_ADMIN_PASSWORD": "0123456789abcdef",
	}))
	auth := client.WithHeader("Authorization", adminBasic("admin", "0123456789abcdef"))
	auth.PostJSON("/admin/booking", map[string]any{"action": "provider_save", "id": "venue"}).AssertStatus(404)
}

func TestBookingProviderReservationLifecycleAndIsolation(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{
		"CHICHI_BOOKING_ENABLED": "true",
		"CHICHI_ADMIN_USERNAME":  "admin",
		"CHICHI_ADMIN_PASSWORD":  "0123456789abcdef",
	}))
	ctx := client.Context()
	var availabilityCalls, createCalls, cancelCalls, rescheduleCalls atomic.Int64
	var lastCreateKey atomic.Value
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer venue-secret-key" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"bad key"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/availability" && r.Method == http.MethodPost:
			availabilityCalls.Add(1)
			_, _ = io.WriteString(w, `{"slots":[{"id":"slot-1","start_at":"2028-01-01T10:00:00Z","end_at":"2028-01-01T11:00:00Z","capacity":2}]}`)
		case r.URL.Path == "/reservations" && r.Method == http.MethodPost:
			createCalls.Add(1)
			lastCreateKey.Store(r.Header.Get("Idempotency-Key"))
			_, _ = io.WriteString(w, `{"id":"prov-res-1","status":"confirmed"}`)
		case r.URL.Path == "/reservations/prov-res-1/cancel" && r.Method == http.MethodPost:
			cancelCalls.Add(1)
			_, _ = io.WriteString(w, `{"status":"cancelled"}`)
		case r.URL.Path == "/reservations/prov-res-1/reschedule" && r.Method == http.MethodPost:
			rescheduleCalls.Add(1)
			_, _ = io.WriteString(w, `{"status":"pending","slot_start":"2028-01-02T10:00:00Z","slot_end":"2028-01-02T11:00:00Z"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"error":"not found"}`)
		}
	}))
	defer server.Close()

	auth := client.WithHeader("Authorization", adminBasic("admin", "0123456789abcdef"))
	auth.PostJSON("/admin/booking", map[string]any{
		"action": "provider_save", "id": "venue", "name": "Venue API", "base_url": server.URL,
		"api_key": "venue-secret-key", "enabled": true, "timeout_ms": 3000,
	}).AssertStatus(200)

	// Provider credentials are encrypted and redacted from listings.
	cipher, err := db.SelectOne[string](ctx, "select ciphertext from chichi_booking_providers where workspace=? and id=?", "default", "venue")
	if err != nil || strings.Contains(cipher, "venue-secret-key") {
		t.Fatalf("booking provider secret stored in plaintext: %v", err)
	}
	providers, err := booking.ListProviders(ctx, "default")
	if err != nil || len(providers) != 1 || providers[0].APIKey != "" || !providers[0].HasKey || !providers[0].Enabled {
		t.Fatalf("provider listing: %v %#v", err, providers)
	}

	// Availability uses the configured provider and returns typed slots.
	body := ""
	res := auth.PostJSON("/admin/booking", map[string]any{
		"action": "availability", "id": "venue", "service_id": "room-1",
		"date_from": "2028-01-01T00:00:00Z", "date_to": "2028-01-02T00:00:00Z", "party_size": 2,
	})
	res.AssertStatus(200)
	body = res.Body
	if !strings.Contains(body, "slot-1") || availabilityCalls.Load() != 1 {
		t.Fatalf("availability response: %s calls=%d", body, availabilityCalls.Load())
	}

	// Reservation is persisted with provider-confirmed status and is idempotent.
	reserve := map[string]any{
		"action": "reserve", "id": "venue", "service_id": "room-1", "scope": "cust-1",
		"slot_start": "2028-01-01T10:00:00Z", "slot_end": "2028-01-01T11:00:00Z",
		"party_size": 2, "idempotency_key": "idem-booking-1",
	}
	res = auth.PostJSON("/admin/booking", reserve)
	res.AssertStatus(200)
	var reserveOut struct {
		Reservation booking.Reservation `json:"reservation"`
	}
	if err := json.Unmarshal([]byte(res.Body), &reserveOut); err != nil || reserveOut.Reservation.ID == "" || reserveOut.Reservation.Status != "confirmed" || reserveOut.Reservation.ProviderRef != "prov-res-1" {
		t.Fatalf("reserve response: %v %s", err, res.Body)
	}
	firstID := reserveOut.Reservation.ID
	if lastCreateKey.Load() != "idem-booking-1" || createCalls.Load() != 1 {
		t.Fatalf("provider idempotency header/calls: %v %d", lastCreateKey.Load(), createCalls.Load())
	}
	res = auth.PostJSON("/admin/booking", reserve)
	res.AssertStatus(200)
	if err := json.Unmarshal([]byte(res.Body), &reserveOut); err != nil || reserveOut.Reservation.ID != firstID || createCalls.Load() != 1 {
		t.Fatalf("idempotent replay duplicated reservation: %v %s calls=%d", err, res.Body, createCalls.Load())
	}
	changed := map[string]any{}
	for k, v := range reserve {
		changed[k] = v
	}
	changed["slot_start"] = "2028-01-01T12:00:00Z"
	changed["slot_end"] = "2028-01-01T13:00:00Z"
	auth.PostJSON("/admin/booking", changed).AssertStatus(422)

	// Reschedule and cancel are confirmed by the provider before changing local state.
	auth.PostJSON("/admin/booking", map[string]any{
		"action": "reschedule", "reservation_id": firstID,
		"slot_start": "2028-01-02T10:00:00Z", "slot_end": "2028-01-02T11:00:00Z", "idempotency_key": "idem-resched-1",
	}).AssertStatus(200)
	if rescheduleCalls.Load() != 1 {
		t.Fatalf("reschedule provider calls: %d", rescheduleCalls.Load())
	}
	res = auth.PostJSON("/admin/booking", map[string]any{
		"action": "cancel", "reservation_id": firstID, "idempotency_key": "idem-cancel-1",
	})
	res.AssertStatus(200)
	if !strings.Contains(res.Body, `"status":"cancelled"`) || cancelCalls.Load() != 1 {
		t.Fatalf("cancel response: %s calls=%d", res.Body, cancelCalls.Load())
	}
	reservations, err := booking.ListReservations(ctx, "default", "cust-1", 10)
	if err != nil || len(reservations) != 1 || reservations[0].Status != "cancelled" || reservations[0].SlotStart.Format(time.RFC3339) != "2028-01-02T10:00:00Z" {
		t.Fatalf("persisted reservation: %v %#v", err, reservations)
	}

	// Workspace isolation: another workspace cannot read or mutate the records.
	if other, err := booking.ListProviders(ctx, "other"); err != nil || len(other) != 0 {
		t.Fatalf("cross-workspace providers: %v %#v", err, other)
	}
	if other, err := booking.ListReservations(ctx, "other", "", 10); err != nil || len(other) != 0 {
		t.Fatalf("cross-workspace reservations: %v %#v", err, other)
	}
	otherRegistry, err := booking.LoadRegistry(ctx, "other")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := booking.CancelReservation(ctx, otherRegistry, "other", firstID, booking.CancelRequest{IdempotencyKey: "cross-cancel"}); err == nil {
		t.Fatal("cross-workspace cancellation succeeded")
	}

	// Sensitive mutations are audit logged.
	audit, err := observability.ListAudit(ctx, observability.AuditFilter{Workspace: "default", Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, event := range audit {
		found[event.Action] = true
	}
	for _, want := range []string{"booking.provider.save", "booking.reservation.create", "booking.reservation.reschedule", "booking.reservation.cancel"} {
		if !found[want] {
			t.Fatalf("missing audit action %s in %#v", want, found)
		}
	}
}
