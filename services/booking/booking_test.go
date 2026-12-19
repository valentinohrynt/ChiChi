package booking

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func jsonResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestBookingConfigValidation(t *testing.T) {
	valid := Config{ID: "venue", Name: "Venue", BaseURL: "https://book.example.com/api", APIKey: "secret", TimeoutMS: 2000}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
	local := valid
	local.BaseURL = "http://127.0.0.1:8080/api"
	if err := local.Validate(); err != nil {
		t.Fatalf("localhost config rejected: %v", err)
	}
	invalid := []Config{
		{ID: "Bad ID", Name: "Venue", BaseURL: "https://book.example.com"},
		{ID: "venue", Name: "", BaseURL: "https://book.example.com"},
		{ID: "venue", Name: "Venue", BaseURL: "http://book.example.com"},
		{ID: "venue", Name: "Venue", BaseURL: "https://user:pass@book.example.com"},
		{ID: "venue", Name: "Venue", BaseURL: "https://book.example.com?x=1"},
		{ID: "venue", Name: "Venue", BaseURL: "https://book.example.com", TimeoutMS: 99999},
	}
	for i, cfg := range invalid {
		if cfg.Validate() == nil {
			t.Fatalf("invalid config %d accepted", i)
		}
	}
	public := Config{ID: "venue", Name: "Venue", BaseURL: "https://book.example.com", APIKey: "secret", HasKey: true}.Public()
	if public.APIKey != "" || !public.HasKey {
		t.Fatalf("public config leaked key: %#v", public)
	}
}

func TestBookingHTTPProviderContract(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	start, end := now.Add(24*time.Hour), now.Add(25*time.Hour)
	paths := []string{}
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		if r.Header.Get("Authorization") != "Bearer secret-key" {
			t.Fatalf("missing bearer auth on %s", r.URL.Path)
		}
		switch r.URL.Path {
		case "/availability":
			var body AvailabilityRequest
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.ServiceID != "room-1" || body.PartySize != 2 {
				t.Fatalf("availability request: %v %#v", err, body)
			}
			return jsonResponse(200, `{"slots":[{"id":"slot-1","start_at":"2027-01-01T10:00:00Z","end_at":"2027-01-01T11:00:00Z","capacity":2}]}`), nil
		case "/reservations":
			if r.Header.Get("Idempotency-Key") != "idem-1" {
				t.Fatalf("missing idempotency key: %q", r.Header.Get("Idempotency-Key"))
			}
			return jsonResponse(200, `{"id":"res-1","provider_ref":"res-1","status":"confirmed"}`), nil
		case "/reservations/res-1/cancel":
			if r.Header.Get("Idempotency-Key") != "cancel-1" {
				t.Fatal("cancel idempotency key missing")
			}
			return jsonResponse(200, `{"status":"cancelled"}`), nil
		case "/reservations/res-1/reschedule":
			return jsonResponse(200, `{"status":"pending","slot_start":"2027-01-02T10:00:00Z","slot_end":"2027-01-02T11:00:00Z"}`), nil
		default:
			t.Fatalf("unexpected provider call %s", r.URL.Path)
			return nil, io.EOF
		}
	})
	provider, err := NewHTTPProvider(Config{
		ID: "venue", Name: "Venue", BaseURL: "https://book.example.com/", APIKey: "secret-key", TimeoutMS: 2000, Transport: transport,
	})
	if err != nil {
		t.Fatal(err)
	}
	slots, err := provider.CheckAvailability(context.Background(), AvailabilityRequest{ServiceID: "room-1", DateFrom: start, DateTo: end, PartySize: 2})
	if err != nil || len(slots) != 1 || slots[0].ID != "slot-1" || slots[0].Capacity != 2 {
		t.Fatalf("availability: %v %#v", err, slots)
	}
	reservation, err := provider.CreateReservation(context.Background(), ReservationRequest{
		Workspace: "default", ProviderID: "venue", ServiceID: "room-1", SlotStart: start, SlotEnd: end, PartySize: 2, IdempotencyKey: "idem-1",
	})
	if err != nil || reservation.ProviderRef != "res-1" || reservation.Status != "confirmed" {
		t.Fatalf("create: %v %#v", err, reservation)
	}
	reservation.ID = "booking-1"
	cancelled, err := provider.CancelReservation(context.Background(), reservation, CancelRequest{IdempotencyKey: "cancel-1"})
	if err != nil || cancelled.Status != "cancelled" {
		t.Fatalf("cancel: %v %#v", err, cancelled)
	}
	rescheduled, err := provider.RescheduleReservation(context.Background(), reservation, RescheduleRequest{
		SlotStart: start.Add(24 * time.Hour), SlotEnd: end.Add(24 * time.Hour), IdempotencyKey: "resched-1",
	})
	if err != nil || rescheduled.Status != "pending" || !rescheduled.SlotStart.Equal(time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("reschedule: %v %#v", err, rescheduled)
	}
	if len(paths) != 4 {
		t.Fatalf("unexpected provider path count: %#v", paths)
	}

	// Provider-reported invalid or unconfirmed states fail explicitly.
	bad, err := NewHTTPProvider(Config{
		ID: "bad", Name: "Bad", BaseURL: "https://book.example.com", APIKey: "k", TimeoutMS: 2000,
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			switch r.URL.Path {
			case "/availability":
				return jsonResponse(200, `{"slots":[{"id":"bad id","start_at":"2027-01-01T10:00:00Z","end_at":"2027-01-01T11:00:00Z"}]}`), nil
			case "/reservations":
				return jsonResponse(200, `{"id":"res-1","status":"mystery"}`), nil
			case "/reservations/res-1/cancel":
				return jsonResponse(200, `{"status":"pending"}`), nil
			default:
				return jsonResponse(500, `{"error":"down"}`), nil
			}
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bad.CheckAvailability(context.Background(), AvailabilityRequest{ServiceID: "room-1", DateFrom: start, DateTo: end, PartySize: 2}); err == nil {
		t.Fatal("invalid provider slot accepted")
	}
	if _, err := bad.CreateReservation(context.Background(), ReservationRequest{
		Workspace: "default", ServiceID: "room-1", SlotStart: start, SlotEnd: end, PartySize: 2, IdempotencyKey: "idem-x",
	}); err == nil {
		t.Fatal("invalid provider reservation state accepted")
	}
	if _, err := bad.CancelReservation(context.Background(), Reservation{ID: "b", ProviderRef: "res-1", Status: "pending"}, CancelRequest{IdempotencyKey: "cancel-x"}); err == nil {
		t.Fatal("unconfirmed provider cancellation accepted")
	}
}
