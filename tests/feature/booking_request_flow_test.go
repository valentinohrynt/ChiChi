package feature_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"app/services/agent"
	"app/services/booking"
	"app/services/gateways"
	"app/services/requests"
	"app/services/workflow"
	"app/services/workflowapp"
	"app/tests"

	"go.laravel.com/crypt"
	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
)

func seedPublishedService(t *testing.T, ctx context.Context, sku string) {
	t.Helper()
	now := time.Now().UTC()
	if _, err := db.Exec(ctx, "insert into chichi_offerings (sku,kind,name,category,description,price_minor,currency,stock,published,created_at,updated_at) values (?,?,?,?,?,?,?,?,?,?,?)",
		sku, "service", "Consultation", "services", "Service consultation", nil, "IDR", nil, true, now, now); err != nil {
		t.Fatalf("insert service offering: %v", err)
	}
}

func seedInboundMessage(t *testing.T, ctx context.Context, scope, eventKey string) int64 {
	t.Helper()
	now := time.Now().UTC()
	if _, err := db.Exec(ctx, "insert into chichi_messages (event_key,scope,gateway_id,route_hash,payload,status,created_at,updated_at) values (?,?,?,?,?,?,?,?)",
		eventKey, scope, "gowa", strings.Repeat("a", 64), "cipher", "pending", now, now); err != nil {
		t.Fatalf("insert message: %v", err)
	}
	row, err := db.SelectOne[struct {
		ID int64 `db:"id"`
	}](ctx, "select id from chichi_messages where event_key=?", eventKey)
	if err != nil {
		t.Fatal(err)
	}
	return row.ID
}

func markReviewDelivered(t *testing.T, ctx context.Context, messageID int64, review string) {
	t.Helper()
	sealed, err := crypt.EncryptString(ctx, review)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "update chichi_messages set status='sent',answer=?,updated_at=? where id=?", sealed, time.Now().UTC(), messageID); err != nil {
		t.Fatal(err)
	}
}

var confirmCodePattern = regexp.MustCompile(`CONFIRM ([A-F0-9]{12})`)

func TestBookingRequestConfirmationFlow(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"CHICHI_BOOKING_ENABLED": "true"}))
	ctx := client.Context()
	seedPublishedService(t, ctx, "SVC-1")
	var creates, availabilities atomic.Int64
	var idempotencyKey atomic.Value
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("Authorization") != "Bearer venue-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/availability":
			availabilities.Add(1)
			var body booking.AvailabilityRequest
			_ = json.NewDecoder(r.Body).Decode(&body)
			// Echo the requested day window as one exact provider slot.
			slotStart := body.DateFrom.Add(12 * time.Hour)
			_, _ = io.WriteString(w, `{"slots":[{"id":"slot-1","start_at":"`+slotStart.Format(time.RFC3339)+`","end_at":"`+slotStart.Add(time.Hour).Format(time.RFC3339)+`","capacity":4}]}`)
		case "/reservations":
			creates.Add(1)
			idempotencyKey.Store(r.Header.Get("Idempotency-Key"))
			_, _ = io.WriteString(w, `{"id":"venue-ref-1","status":"confirmed"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	if err := booking.SaveProvider(ctx, booking.Config{
		ID: "venue", Workspace: "default", Name: "Venue", BaseURL: server.URL, APIKey: "venue-key", Enabled: true, TimeoutMS: 2000,
	}, ""); err != nil {
		t.Fatal(err)
	}
	cfg := requests.Config{Enabled: true, Mode: "local", BookingEnabled: true, BookingProviderID: "venue"}
	scopeName := "scope-booking-confirm"
	messageID := seedInboundMessage(t, ctx, scopeName, "evt-booking-confirm")
	scope := requests.Scope{MessageID: messageID, Scope: scopeName, Gateway: "gowa", Message: gateways.Message{ID: "m1", Chat: scopeName}}
	slot := "2031-01-01T10:00:00Z"
	items := []agent.RequestItem{{SKU: "SVC-1", Quantity: 2}}
	review, err := cfg.Prepare(ctx, scope, agent.RequestArgs{Kind: "booking", Items: items, Slot: &slot})
	if err != nil {
		t.Fatalf("prepare booking review: %v", err)
	}
	match := confirmCodePattern.FindStringSubmatch(review)
	if len(match) != 2 || !strings.Contains(review, "Booking provider: venue") || !strings.Contains(review, "Provider availability:") {
		t.Fatalf("provider-backed review missing details: %s", review)
	}
	if creates.Load() != 0 || availabilities.Load() != 1 {
		t.Fatalf("prepare side effects: creates=%d availability=%d", creates.Load(), availabilities.Load())
	}
	if _, err := cfg.Apply(ctx, scope, "CONFIRM", "WRONGCODE123"); err != nil {
		t.Fatal(err)
	}
	if creates.Load() != 0 {
		t.Fatal("unconfirmed request created a reservation")
	}
	markReviewDelivered(t, ctx, messageID, review)
	answer, err := cfg.Apply(ctx, scope, "CONFIRM", match[1])
	if err != nil {
		t.Fatalf("confirm booking: %v", err)
	}
	if !strings.Contains(answer, "confirmed") || !strings.Contains(answer, "venue-ref-1") || creates.Load() != 1 {
		t.Fatalf("confirmation response: %q creates=%d", answer, creates.Load())
	}
	reqRow, err := db.SelectOne[requests.Row](ctx, "select * from chichi_requests where review_message_id=?", messageID)
	if err != nil || reqRow.Status != "confirmed" || reqRow.ExternalID == nil || *reqRow.ExternalID != "venue-ref-1" {
		t.Fatalf("request persistence: %v %#v", err, reqRow)
	}
	if idempotencyKey.Load() != reqRow.ID || len(reqRow.ID) != 32 {
		t.Fatalf("provider idempotency key %v does not match request %s", idempotencyKey.Load(), reqRow.ID)
	}
	reservations, err := booking.ListReservations(ctx, "default", "", 10)
	if err != nil || len(reservations) != 1 || reservations[0].Status != "confirmed" || reservations[0].ProviderRef != "venue-ref-1" {
		t.Fatalf("reservation persistence: %v %#v", err, reservations)
	}
	// Duplicate CONFIRM is idempotent and never calls the provider twice.
	duplicate, err := cfg.Apply(ctx, scope, "CONFIRM", match[1])
	if err != nil || !strings.Contains(duplicate, "confirmed") || creates.Load() != 1 {
		t.Fatalf("duplicate confirm: %v %q creates=%d", err, duplicate, creates.Load())
	}
	// Another workspace cannot read the reservation.
	if _, err := booking.GetReservation(ctx, "other", reservations[0].ID); err == nil {
		t.Fatal("cross-workspace reservation read succeeded")
	}
	// Crash recovery reconciles a provider-persisted reservation without
	// calling the provider again.
	if _, err := db.Exec(ctx, "update chichi_requests set status='processing',external_id=null where id=?", reqRow.ID); err != nil {
		t.Fatal(err)
	}
	if err := requests.RecoverProviderBookings(ctx); err != nil {
		t.Fatal(err)
	}
	recovered, err := db.SelectOne[requests.Row](ctx, "select * from chichi_requests where id=?", reqRow.ID)
	if err != nil || recovered.Status != "confirmed" || recovered.ExternalID == nil || *recovered.ExternalID != "venue-ref-1" || creates.Load() != 1 {
		t.Fatalf("recovered request: %v %#v creates=%d", err, recovered, creates.Load())
	}
}

func TestBookingRequestProviderStatesAndPreflightRejection(t *testing.T) {
	for _, tc := range []struct {
		name        string
		provider    func(http.ResponseWriter, *http.Request)
		wantStatus  string
		wantReceipt string
	}{
		{
			name: "pending",
			provider: func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, `{"id":"venue-pending-1","status":"pending"}`)
			},
			wantStatus: "received", wantReceipt: "pending provider confirmation",
		},
		{
			name: "rejected",
			provider: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusUnprocessableEntity)
				_, _ = io.WriteString(w, `{"error":"slot taken"}`)
			},
			wantStatus: "rejected", wantReceipt: "rejected by the booking provider",
		},
		{
			name: "ambiguous-outcome",
			provider: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = io.WriteString(w, `{"error":"upstream"}`)
			},
			wantStatus: "unknown", wantReceipt: "outcome uncertain",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := tests.New(t, laraveltest.Env(map[string]string{"CHICHI_BOOKING_ENABLED": "true"}))
			ctx := client.Context()
			seedPublishedService(t, ctx, "SVC-1")
			var creates atomic.Int64
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/availability":
					_, _ = io.WriteString(w, `{"slots":[{"id":"slot-1","start_at":"2031-01-01T10:00:00Z","end_at":"2031-01-01T11:00:00Z","capacity":4}]}`)
				case "/reservations":
					creates.Add(1)
					tc.provider(w, r)
				default:
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer server.Close()
			if err := booking.SaveProvider(ctx, booking.Config{
				ID: "venue", Workspace: "default", Name: "Venue", BaseURL: server.URL, APIKey: "venue-key", Enabled: true, TimeoutMS: 2000,
			}, ""); err != nil {
				t.Fatal(err)
			}
			cfg := requests.Config{Enabled: true, Mode: "local", BookingEnabled: true, BookingProviderID: "venue"}
			scopeName := "scope-" + strings.ReplaceAll(tc.name, "-", "_")
			messageID := seedInboundMessage(t, ctx, scopeName, "evt-"+tc.name)
			scope := requests.Scope{MessageID: messageID, Scope: scopeName, Gateway: "gowa", Message: gateways.Message{ID: "m1", Chat: scopeName}}
			slot := "2031-01-01T10:00:00Z"
			review, err := cfg.Prepare(ctx, scope, agent.RequestArgs{Kind: "booking", Items: []agent.RequestItem{{SKU: "SVC-1", Quantity: 1}}, Slot: &slot})
			if err != nil {
				t.Fatalf("prepare: %v", err)
			}
			match := confirmCodePattern.FindStringSubmatch(review)
			if len(match) != 2 {
				t.Fatalf("review missing code: %s", review)
			}
			markReviewDelivered(t, ctx, messageID, review)
			answer, err := cfg.Apply(ctx, scope, "CONFIRM", match[1])
			if err != nil {
				t.Fatalf("apply: %v", err)
			}
			if !strings.Contains(answer, tc.wantReceipt) || creates.Load() != 1 {
				t.Fatalf("response %q calls=%d want %q", answer, creates.Load(), tc.wantReceipt)
			}
			row, err := db.SelectOne[requests.Row](ctx, "select * from chichi_requests where review_message_id=?", messageID)
			if err != nil || row.Status != tc.wantStatus {
				t.Fatalf("request status %#v err=%v want %s", row, err, tc.wantStatus)
			}
			if tc.wantStatus == "received" && strings.Contains(answer, "confirmed") {
				t.Fatalf("pending provider state reported as confirmed: %q", answer)
			}
		})
	}
}

func TestBookingRequestRejectsUnavailableSlotAndMissingProvider(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"CHICHI_BOOKING_ENABLED": "true"}))
	ctx := client.Context()
	seedPublishedService(t, ctx, "SVC-1")
	scopeName := "scope-booking-unavailable"
	messageID := seedInboundMessage(t, ctx, scopeName, "evt-booking-unavailable")
	scope := requests.Scope{MessageID: messageID, Scope: scopeName, Gateway: "gowa", Message: gateways.Message{ID: "m1", Chat: scopeName}}
	slot := "2031-01-01T10:00:00Z"
	// Missing provider: booking preparation must fail rather than pretend.
	cfg := requests.Config{Enabled: true, Mode: "local", BookingEnabled: true}
	if _, err := cfg.Prepare(ctx, scope, agent.RequestArgs{Kind: "booking", Items: []agent.RequestItem{{SKU: "SVC-1", Quantity: 1}}, Slot: &slot}); err == nil {
		t.Fatal("booking prepared without a configured provider")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/availability" {
			_, _ = io.WriteString(w, `{"slots":[]}`)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()
	if err := booking.SaveProvider(ctx, booking.Config{
		ID: "venue", Workspace: "default", Name: "Venue", BaseURL: server.URL, APIKey: "", Enabled: true, TimeoutMS: 2000,
	}, ""); err != nil {
		t.Fatal(err)
	}
	cfg.BookingProviderID = "venue"
	answer, err := cfg.Prepare(ctx, scope, agent.RequestArgs{Kind: "booking", Items: []agent.RequestItem{{SKU: "SVC-1", Quantity: 1}}, Slot: &slot})
	if err != nil || !strings.Contains(answer, "No availability") {
		t.Fatalf("unavailable slot response: %v %q", err, answer)
	}
	count, err := db.SelectOne[int64](ctx, "select count(*) from chichi_requests where review_message_id=?", messageID)
	if err != nil || count != 0 {
		t.Fatalf("unavailable booking created a draft: %d %v", count, err)
	}
}

func TestWorkflowBookingNodesAreProviderConfirmedAndApprovalGated(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"CHICHI_BOOKING_ENABLED": "true"}))
	ctx := client.Context()
	var availabilityCalls, createCalls, rescheduleCalls, cancelCalls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/availability":
			availabilityCalls.Add(1)
			_, _ = io.WriteString(w, `{"slots":[{"id":"slot-1","start_at":"2031-01-01T10:00:00Z","end_at":"2031-01-01T11:00:00Z","capacity":4}]}`)
		case r.URL.Path == "/reservations":
			createCalls.Add(1)
			_, _ = io.WriteString(w, `{"id":"wf-venue-ref-1","status":"confirmed"}`)
		case r.URL.Path == "/reservations/wf-venue-ref-1/reschedule":
			rescheduleCalls.Add(1)
			_, _ = io.WriteString(w, `{"status":"pending","slot_start":"2031-01-02T10:00:00Z","slot_end":"2031-01-02T11:00:00Z"}`)
		case r.URL.Path == "/reservations/wf-venue-ref-1/cancel":
			cancelCalls.Add(1)
			_, _ = io.WriteString(w, `{"status":"cancelled"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	if err := booking.SaveProvider(ctx, booking.Config{
		ID: "venue", Workspace: "default", Name: "Venue", BaseURL: server.URL, APIKey: "venue-key", Enabled: true, TimeoutMS: 2000,
	}, ""); err != nil {
		t.Fatal(err)
	}
	registry := workflow.BuiltinRegistry()
	engine := newWorkflowTestEngine()
	createDef := workflow.Definition{
		SchemaVersion: workflow.SchemaVersion, ID: "wf-booking-create", Workspace: "default", Name: "Booking Create",
		Trigger: workflow.Trigger{Type: "incoming_message"},
		Nodes: []workflow.Node{
			{ID: "start", Type: "incoming_message"},
			{ID: "availability", Type: "booking_query", Config: map[string]any{
				"action": "availability", "provider_id": "venue", "service_id": "SVC-1",
				"date_from": "2031-01-01T00:00:00Z", "date_to": "2031-01-02T00:00:00Z", "party_size": 2,
			}},
			{ID: "approve", Type: "human_approval", Config: map[string]any{"prompt": "Create the reservation?"}},
			{ID: "reserve", Type: "booking_reservation", Config: map[string]any{
				"action": "create", "provider_id": "venue", "service_id": "SVC-1",
				"slot_start": "2031-01-01T10:00:00Z", "slot_end": "2031-01-01T11:00:00Z",
				"party_size": 2, "scope": "cust-wf",
			}},
			{ID: "end", Type: "end"},
		},
		Edges: []workflow.Edge{
			{From: "start", To: "availability"}, {From: "availability", To: "approve"},
			{From: "approve", FromPort: "approved", To: "reserve"}, {From: "reserve", To: "end"},
		},
		Permissions: workflow.Permissions{AllowExternalMutations: true, RequireApproval: true},
		Limits:      workflow.Limits{MaxSteps: 20, MaxParallel: 2, MaxDurationMS: 30000},
	}
	if err := workflow.ValidateDefinition(createDef, registry); err != nil {
		t.Fatalf("valid booking workflow rejected: %v", err)
	}
	if err := workflowapp.ValidateExecutableContext(ctx, createDef, engine, registry); err != nil {
		t.Fatalf("executable booking workflow rejected: %v", err)
	}
	unsafe := createDef
	unsafe.Permissions.AllowExternalMutations = false
	if err := workflow.ValidateDefinition(unsafe, registry); err == nil {
		t.Fatal("booking mutation workflow without external mutation permission accepted")
	}
	definitions := map[string]workflow.Definition{createDef.ID: createDef}
	engine.DefinitionResolver = func(_ context.Context, id string, _ int) (workflow.Definition, error) {
		def, ok := definitions[id]
		if !ok {
			return workflow.Definition{}, io.EOF
		}
		return def, nil
	}
	result, err := engine.Run(ctx, createDef, map[string]any{"message": "book"}, workflow.RunOptions{IdempotencyKey: "wf-book-1"})
	if err != nil || result.Status != workflow.StatusWaitingApproval || availabilityCalls.Load() != 1 || createCalls.Load() != 0 {
		t.Fatalf("booking approval gate: %v %#v availability=%d create=%d", err, result, availabilityCalls.Load(), createCalls.Load())
	}
	result, err = engine.Resume(ctx, result.RunID, "approved", "operator")
	if err != nil || result.Status != workflow.StatusCompleted || createCalls.Load() != 1 {
		t.Fatalf("approved booking create: %v %#v create=%d", err, result, createCalls.Load())
	}
	events, err := workflow.NewDBStore().ListEvents(ctx, result.RunID)
	if err != nil {
		t.Fatal(err)
	}
	created := false
	for _, event := range events {
		if event.NodeID == "reserve" && event.Kind == "node_completed" {
			if output, ok := event.Data["output"].(map[string]any); ok && output["confirmed"] == true {
				if reservation, ok := output["reservation"].(map[string]any); ok && reservation["provider_ref"] == "wf-venue-ref-1" && reservation["status"] == "confirmed" {
					created = true
				}
			}
		}
	}
	if !created {
		t.Fatalf("provider-confirmed reservation output missing: %#v", events)
	}
	again, err := engine.Run(ctx, createDef, map[string]any{"message": "book"}, workflow.RunOptions{IdempotencyKey: "wf-book-1"})
	if err != nil || again.RunID != result.RunID || availabilityCalls.Load() != 1 || createCalls.Load() != 1 {
		t.Fatalf("booking workflow replay duplicated calls: %v %#v availability=%d create=%d", err, again, availabilityCalls.Load(), createCalls.Load())
	}
	reservations, err := booking.ListReservations(ctx, "default", "", 10)
	if err != nil || len(reservations) != 1 {
		t.Fatalf("workflow reservations: %v %#v", err, reservations)
	}
	id := reservations[0].ID
	makeAction := func(workflowID, action, start, end, key string) workflow.Definition {
		return workflow.Definition{
			SchemaVersion: workflow.SchemaVersion, ID: workflowID, Workspace: "default", Name: action,
			Trigger: workflow.Trigger{Type: "incoming_message"},
			Nodes: []workflow.Node{
				{ID: "start", Type: "incoming_message"},
				{ID: "approve", Type: "human_approval", Config: map[string]any{"prompt": "Approve " + action + "?"}},
				{ID: "change", Type: "booking_reservation", Config: map[string]any{
					"action": action, "provider_id": "venue", "reservation_id": id,
					"slot_start": start, "slot_end": end, "idempotency_key": key,
				}},
				{ID: "end", Type: "end"},
			},
			Edges: []workflow.Edge{
				{From: "start", To: "approve"}, {From: "approve", FromPort: "approved", To: "change"}, {From: "change", To: "end"},
			},
			Permissions: workflow.Permissions{AllowExternalMutations: true, RequireApproval: true},
			Limits:      workflow.Limits{MaxSteps: 20, MaxParallel: 2, MaxDurationMS: 30000},
		}
	}
	rescheduleDef := makeAction("wf-booking-reschedule", "reschedule", "2031-01-02T10:00:00Z", "2031-01-02T11:00:00Z", "wf-resched-key-1")
	if err := workflow.ValidateDefinition(rescheduleDef, registry); err != nil {
		t.Fatal(err)
	}
	definitions[rescheduleDef.ID] = rescheduleDef
	rescheduleRun, err := engine.Run(ctx, rescheduleDef, map[string]any{}, workflow.RunOptions{IdempotencyKey: "wf-resched-run"})
	if err != nil || rescheduleRun.Status != workflow.StatusWaitingApproval {
		t.Fatalf("reschedule approval: %v %#v", err, rescheduleRun)
	}
	rescheduleRun, err = engine.Resume(ctx, rescheduleRun.RunID, "approved", "operator")
	if err != nil || rescheduleRun.Status != workflow.StatusCompleted || rescheduleCalls.Load() != 1 {
		t.Fatalf("reschedule execution: %v %#v calls=%d", err, rescheduleRun, rescheduleCalls.Load())
	}
	updated, err := booking.GetReservation(ctx, "default", id)
	if err != nil || updated.Status != "pending" || updated.SlotStart.Format(time.RFC3339) != "2031-01-02T10:00:00Z" {
		t.Fatalf("rescheduled reservation: %v %#v", err, updated)
	}
	cancelDef := makeAction("wf-booking-cancel", "cancel", "", "", "wf-cancel-key-1")
	if err := workflow.ValidateDefinition(cancelDef, registry); err != nil {
		t.Fatal(err)
	}
	definitions[cancelDef.ID] = cancelDef
	cancelRun, err := engine.Run(ctx, cancelDef, map[string]any{}, workflow.RunOptions{IdempotencyKey: "wf-cancel-run"})
	if err != nil || cancelRun.Status != workflow.StatusWaitingApproval {
		t.Fatalf("cancel approval: %v %#v", err, cancelRun)
	}
	cancelRun, err = engine.Resume(ctx, cancelRun.RunID, "approved", "operator")
	if err != nil || cancelRun.Status != workflow.StatusCompleted || cancelCalls.Load() != 1 {
		t.Fatalf("cancel execution: %v %#v calls=%d", err, cancelRun, cancelCalls.Load())
	}
	cancelled, err := booking.GetReservation(ctx, "default", id)
	if err != nil || cancelled.Status != "cancelled" {
		t.Fatalf("cancelled reservation: %v %#v", err, cancelled)
	}
}

func TestConcurrentBookingCreationIsIdempotent(t *testing.T) {
	client := tests.New(t, laraveltest.Env(map[string]string{"CHICHI_BOOKING_ENABLED": "true"}))
	ctx := client.Context()
	var createCalls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/reservations" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		createCalls.Add(1)
		time.Sleep(40 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"concurrent-ref-1","status":"confirmed"}`)
	}))
	defer server.Close()
	if err := booking.SaveProvider(ctx, booking.Config{
		ID: "venue", Workspace: "default", Name: "Venue", BaseURL: server.URL, APIKey: "venue-key", Enabled: true, TimeoutMS: 2000,
	}, ""); err != nil {
		t.Fatal(err)
	}
	registry, err := booking.LoadRegistry(ctx, "default")
	if err != nil {
		t.Fatal(err)
	}
	request := booking.ReservationRequest{
		Workspace: "default", ProviderID: "venue", Scope: "cust-concurrent", ServiceID: "SVC-1",
		SlotStart: time.Date(2031, 1, 1, 10, 0, 0, 0, time.UTC), SlotEnd: time.Date(2031, 1, 1, 11, 0, 0, 0, time.UTC),
		PartySize: 2, IdempotencyKey: "same-request-1",
	}
	results := make([]booking.Reservation, 6)
	errs := make([]error, 6)
	var wg sync.WaitGroup
	for i := range results {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			results[index], errs[index] = booking.CreateReservation(ctx, registry, "venue", request)
		}(i)
	}
	wg.Wait()
	for i := range results {
		if errs[i] != nil || results[i].ID == "" || results[i].Status != "confirmed" || results[i].ID != results[0].ID {
			t.Fatalf("concurrent booking %d: err=%v %#v", i, errs[i], results[i])
		}
	}
	if createCalls.Load() != 1 {
		t.Fatalf("concurrent duplicate requests reached provider %d times", createCalls.Load())
	}
}
