package admin

import (
	"strings"
	"time"

	"app/services"
	"app/services/booking"
	"app/services/operators"

	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

func bookingEnabled(r *web.Request) bool {
	return services.From(r).Features.BookingEnabled
}

// BookingIndex renders the workspace booking provider and reservation console.
// Provider credentials are never returned; only HasKey is exposed.
func BookingIndex(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	if !bookingEnabled(r) {
		return inertia.Render("Booking", inertia.Props{
			"role": "admin", "enabled": false, "providers": []any{}, "reservations": []any{},
		})
	}
	providers, err := booking.ListProviders(r, "default")
	if err != nil {
		return web.Abort(503)
	}
	scope := strings.TrimSpace(r.URL.Query().Get("scope"))
	reservations, err := booking.ListReservations(r, "default", scope, 100)
	if err != nil {
		return web.Abort(503)
	}
	return inertia.Render("Booking", inertia.Props{
		"role": "admin", "enabled": true, "providers": providers, "reservations": reservations,
	})
}

// BookingAction handles provider configuration and provider-confirmed
// reservation lifecycle actions. A reservation is only persisted as confirmed
// when the external booking provider reports that state.
func BookingAction(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	if !bookingEnabled(r) {
		return web.JSON(map[string]string{"error": "Booking integration is disabled."}).WithStatus(404)
	}
	var f struct {
		Action         string `json:"action"`
		ID             string `json:"id"`
		Revision       string `json:"revision"`
		Name           string `json:"name"`
		BaseURL        string `json:"base_url"`
		APIKey         string `json:"api_key"`
		Enabled        bool   `json:"enabled"`
		TimeoutMS      int    `json:"timeout_ms"`
		ServiceID      string `json:"service_id"`
		DateFrom       string `json:"date_from"`
		DateTo         string `json:"date_to"`
		PartySize      int    `json:"party_size"`
		Scope          string `json:"scope"`
		SlotStart      string `json:"slot_start"`
		SlotEnd        string `json:"slot_end"`
		IdempotencyKey string `json:"idempotency_key"`
		ReservationID  string `json:"reservation_id"`
		Confirmation   string `json:"confirmation"`
	}
	if r.BindInto(&f) != nil || len(f.APIKey) > 2048 || len(f.Name) > 120 || len(f.BaseURL) > 2048 {
		return web.JSON(map[string]string{"error": "Invalid booking request."}).WithStatus(422)
	}
	audit := func(action, id string, details map[string]any) *web.Response {
		if err := recordAudit(r, action, "booking", id, "success", details); err != nil {
			return web.JSON(map[string]string{"error": "Booking action completed but audit logging failed."}).WithStatus(503)
		}
		return nil
	}
	switch f.Action {
	case "provider_save":
		cfg := booking.Config{
			ID: f.ID, Workspace: "default", Name: f.Name, BaseURL: f.BaseURL,
			APIKey: f.APIKey, Enabled: f.Enabled, TimeoutMS: f.TimeoutMS,
		}
		if err := booking.SaveProvider(r, cfg, f.Revision); err != nil {
			return web.JSON(map[string]string{"error": err.Error()}).WithStatus(422)
		}
		if failed := audit("booking.provider.save", f.ID, map[string]any{"enabled": f.Enabled, "base_url": f.BaseURL}); failed != nil {
			return failed
		}
		return web.JSON(map[string]any{"id": f.ID, "saved": true})
	case "availability":
		from, fromErr := time.Parse(time.RFC3339, strings.TrimSpace(f.DateFrom))
		to, toErr := time.Parse(time.RFC3339, strings.TrimSpace(f.DateTo))
		request := booking.AvailabilityRequest{ServiceID: f.ServiceID, DateFrom: from, DateTo: to, PartySize: f.PartySize}
		if fromErr != nil || toErr != nil || request.Validate() != nil {
			return web.JSON(map[string]string{"error": "Provider, service ID, RFC3339 date range and party size are required."}).WithStatus(422)
		}
		registry, err := booking.LoadRegistry(r, "default")
		if err != nil {
			return web.JSON(map[string]string{"error": "Booking provider configuration is unavailable."}).WithStatus(503)
		}
		slots, err := booking.CheckAvailability(r, registry, f.ID, request)
		if err != nil {
			return web.JSON(map[string]string{"error": err.Error()}).WithStatus(422)
		}
		return web.JSON(map[string]any{"provider_id": f.ID, "slots": slots})
	case "reserve":
		start, startErr := time.Parse(time.RFC3339, strings.TrimSpace(f.SlotStart))
		end, endErr := time.Parse(time.RFC3339, strings.TrimSpace(f.SlotEnd))
		request := booking.ReservationRequest{
			Workspace: "default", ProviderID: f.ID, Scope: f.Scope, ServiceID: f.ServiceID,
			SlotStart: start, SlotEnd: end, PartySize: f.PartySize, IdempotencyKey: f.IdempotencyKey,
		}
		if startErr != nil || endErr != nil || request.Validate() != nil {
			return web.JSON(map[string]string{"error": "Provider, service ID, RFC3339 slot range, party size and idempotency key are required."}).WithStatus(422)
		}
		registry, err := booking.LoadRegistry(r, "default")
		if err != nil {
			return web.JSON(map[string]string{"error": "Booking provider configuration is unavailable."}).WithStatus(503)
		}
		reservation, err := booking.CreateReservation(r, registry, f.ID, request)
		if err != nil {
			return web.JSON(map[string]string{"error": err.Error()}).WithStatus(422)
		}
		if failed := audit("booking.reservation.create", reservation.ID, map[string]any{
			"provider_id": f.ID, "provider_ref": reservation.ProviderRef, "status": reservation.Status,
		}); failed != nil {
			return failed
		}
		return web.JSON(map[string]any{"reservation": reservation})
	case "cancel":
		if strings.TrimSpace(f.ReservationID) == "" || strings.TrimSpace(f.IdempotencyKey) == "" {
			return web.JSON(map[string]string{"error": "Reservation ID and idempotency key are required."}).WithStatus(422)
		}
		registry, err := booking.LoadRegistry(r, "default")
		if err != nil {
			return web.JSON(map[string]string{"error": "Booking provider configuration is unavailable."}).WithStatus(503)
		}
		reservation, err := booking.CancelReservation(r, registry, "default", strings.TrimSpace(f.ReservationID), booking.CancelRequest{IdempotencyKey: f.IdempotencyKey})
		if err != nil {
			return web.JSON(map[string]string{"error": err.Error()}).WithStatus(422)
		}
		if failed := audit("booking.reservation.cancel", reservation.ID, map[string]any{"status": reservation.Status}); failed != nil {
			return failed
		}
		return web.JSON(map[string]any{"reservation": reservation})
	case "reschedule":
		start, startErr := time.Parse(time.RFC3339, strings.TrimSpace(f.SlotStart))
		end, endErr := time.Parse(time.RFC3339, strings.TrimSpace(f.SlotEnd))
		if strings.TrimSpace(f.ReservationID) == "" || startErr != nil || endErr != nil {
			return web.JSON(map[string]string{"error": "Reservation ID and RFC3339 slot range are required."}).WithStatus(422)
		}
		registry, err := booking.LoadRegistry(r, "default")
		if err != nil {
			return web.JSON(map[string]string{"error": "Booking provider configuration is unavailable."}).WithStatus(503)
		}
		reservation, err := booking.RescheduleReservation(r, registry, "default", strings.TrimSpace(f.ReservationID), booking.RescheduleRequest{
			SlotStart: start, SlotEnd: end, IdempotencyKey: f.IdempotencyKey,
		})
		if err != nil {
			return web.JSON(map[string]string{"error": err.Error()}).WithStatus(422)
		}
		if failed := audit("booking.reservation.reschedule", reservation.ID, map[string]any{"status": reservation.Status}); failed != nil {
			return failed
		}
		return web.JSON(map[string]any{"reservation": reservation})
	default:
		return web.JSON(map[string]string{"error": "Unsupported booking action."}).WithStatus(422)
	}
}
