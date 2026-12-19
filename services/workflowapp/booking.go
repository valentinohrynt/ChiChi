package workflowapp

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"app/services"
	"app/services/booking"
	"app/services/integrations"
	"app/services/observability"
	"app/services/workflow"
)

var bookingScopePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
var bookingIdempotencyPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)

func workflowBookingReady(ctx context.Context) bool {
	svc := services.From(ctx)
	if !svc.Features.BookingEnabled {
		return false
	}
	registry, err := booking.LoadRegistry(ctx, "default")
	if err != nil {
		return false
	}
	return len(registry.IDs()) > 0
}

func renderedTime(req workflow.HandlerRequest, key string, required bool) (time.Time, error) {
	raw := strings.TrimSpace(renderString(req, key))
	if raw == "" {
		if required {
			return time.Time{}, errors.New(key + " is required")
		}
		return time.Time{}, nil
	}
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, errors.New("invalid RFC3339 " + key)
	}
	return parsed, nil
}

func renderedInt(req workflow.HandlerRequest, key string, fallback, minimum, maximum int) (int, error) {
	raw, ok := req.Node.Config[key]
	if !ok || raw == nil {
		return fallback, nil
	}
	value := fallback
	switch v := raw.(type) {
	case float64:
		value = int(v)
	case int:
		value = v
	case int64:
		value = int(v)
	case string:
		rendered := strings.TrimSpace(workflow.RenderTemplate(v, req.Root()))
		if rendered == "" {
			return fallback, nil
		}
		parsed, err := strconv.Atoi(rendered)
		if err != nil {
			return 0, errors.New("invalid integer " + key)
		}
		value = parsed
	default:
		return 0, errors.New("invalid integer " + key)
	}
	if value < minimum || value > maximum {
		return 0, errors.New(key + " out of range")
	}
	return value, nil
}

func bookingWorkspaceRegistry(ctx context.Context, req workflow.HandlerRequest) (*booking.Registry, error) {
	if !services.From(ctx).Features.BookingEnabled {
		return nil, nodeError("configuration", "booking integration is disabled by feature flag", false, nil)
	}
	workspace := workspaceOf(req)
	registry, err := booking.LoadRegistry(ctx, workspace)
	if err != nil {
		return nil, nodeError("configuration", "booking provider configuration is unavailable", false, err)
	}
	if len(registry.IDs()) == 0 {
		return nil, nodeError("configuration", "booking provider not configured", false, nil)
	}
	return registry, nil
}

func bookingRegistryForRequest(ctx context.Context, req workflow.HandlerRequest) (*booking.Registry, string, error) {
	registry, err := bookingWorkspaceRegistry(ctx, req)
	if err != nil {
		return nil, "", err
	}
	providerID, err := booking.SelectProvider(registry, renderString(req, "provider_id"))
	if err != nil {
		return nil, "", nodeError("configuration", err.Error(), false, err)
	}
	return registry, providerID, nil
}

func bookingNodeError(err error, readOnly bool) error {
	if err == nil {
		return nil
	}
	var pe *booking.ProviderError
	if errors.As(err, &pe) {
		class := "provider_" + pe.Kind
		retryable := pe.Retryable
		message := "booking provider request failed"
		switch pe.Kind {
		case "rejected":
			message = "booking provider rejected the request"
		case "rate_limited":
			message = "booking provider rate limited the request"
		case "timeout":
			message = "booking provider timed out"
		case "unavailable":
			message = "booking provider unavailable"
		case "outcome_unknown", "invalid_response":
			message = "booking provider did not confirm the outcome; do not retry automatically"
			retryable = false
		}
		if !readOnly && pe.Kind == "unavailable" {
			// Mutating calls classify uncertain transport/server failures as
			// outcome_unknown; retain non-retryable safety if a provider ever
			// surfaces this directly.
			retryable = false
		}
		return nodeError(class, message, retryable, pe)
	}
	if readOnly {
		return nodeError("booking", "booking query failed: "+maskSecrets(err.Error()), false, err)
	}
	return nodeError("booking", "booking operation did not complete: "+maskSecrets(err.Error()), false, err)
}

func reservationOutput(reservation booking.Reservation) map[string]any {
	return map[string]any{
		"id": reservation.ID, "provider_id": reservation.ProviderID,
		"provider_ref": reservation.ProviderRef, "status": reservation.Status,
		"service_id": reservation.ServiceID, "slot_start": reservation.SlotStart,
		"slot_end": reservation.SlotEnd, "party_size": reservation.PartySize,
		"scope": reservation.Scope,
	}
}

func recordBookingNodeAudit(ctx context.Context, req workflow.HandlerRequest, action string, reservation booking.Reservation, failed bool) map[string]any {
	metadata := map[string]any{
		"provider_id": reservation.ProviderID, "reservation_id": reservation.ID,
		"provider_ref": reservation.ProviderRef, "provider_status": reservation.Status,
		"node_id": req.Node.ID,
	}
	outcome := "success"
	if failed {
		outcome = "failure"
	}
	if err := observability.RecordAudit(ctx, observability.AuditEvent{
		Workspace: workspaceOf(req), Actor: workflowActor(req.WorkflowID), Action: action,
		ResourceType: "booking", ResourceID: reservation.ID, Outcome: outcome,
		Details: map[string]any{
			"provider_id": reservation.ProviderID, "provider_ref": reservation.ProviderRef,
			"status": reservation.Status, "node_id": req.Node.ID, "run_id": req.RunID,
		},
	}); err != nil {
		metadata["audit_warning"] = true
	}
	return metadata
}

func bookingQueryNodeHandler(ctx context.Context, req workflow.HandlerRequest) (workflow.HandlerResult, error) {
	action := stringConfig(req.Node.Config, "action")
	switch action {
	case "availability":
		from, err := renderedTime(req, "date_from", true)
		if err != nil {
			return workflow.HandlerResult{}, nodeError("validation", err.Error(), false, err)
		}
		to, err := renderedTime(req, "date_to", true)
		if err != nil {
			return workflow.HandlerResult{}, nodeError("validation", err.Error(), false, err)
		}
		party, err := renderedInt(req, "party_size", 1, 1, 100)
		if err != nil {
			return workflow.HandlerResult{}, nodeError("validation", err.Error(), false, err)
		}
		request := booking.AvailabilityRequest{
			ServiceID: renderString(req, "service_id"), DateFrom: from, DateTo: to, PartySize: party,
		}
		if err := request.Validate(); err != nil {
			return workflow.HandlerResult{}, nodeError("validation", "invalid booking availability request", false, err)
		}
		registry, providerID, err := bookingRegistryForRequest(ctx, req)
		if err != nil {
			return workflow.HandlerResult{}, err
		}
		if req.DryRun {
			return workflow.HandlerResult{Output: map[string]any{
				"dry_run": true, "provider_id": providerID, "action": "availability",
			}}, nil
		}
		slots, err := booking.CheckAvailability(ctx, registry, providerID, request)
		if err != nil {
			return workflow.HandlerResult{}, bookingNodeError(err, true)
		}
		return workflow.HandlerResult{Output: map[string]any{
			"provider_id": providerID, "service_id": request.ServiceID,
			"slots": slots, "count": len(slots), "action": "availability",
		}, Metadata: map[string]any{"provider_id": providerID}}, nil
	case "get":
		id := renderString(req, "reservation_id")
		if id == "" {
			return workflow.HandlerResult{}, nodeError("validation", "reservation_id required", false, nil)
		}
		reservation, err := booking.GetReservation(ctx, workspaceOf(req), id)
		if err != nil {
			return workflow.HandlerResult{}, nodeError("booking", "reservation not found in this workspace", false, err)
		}
		return workflow.HandlerResult{Output: map[string]any{
			"reservation": reservationOutput(reservation), "action": "get",
		}, Metadata: map[string]any{"provider_id": reservation.ProviderID}}, nil
	default:
		return workflow.HandlerResult{}, nodeError("validation", "booking query action must be availability or get", false, nil)
	}
}

func bookingIdempotencyKey(req workflow.HandlerRequest) (string, error) {
	key := strings.TrimSpace(renderString(req, "idempotency_key"))
	if key == "" {
		key = req.IdempotencyKey
	}
	if bookingIdempotencyPattern.MatchString(key) {
		return key, nil
	}
	if strings.TrimSpace(renderString(req, "idempotency_key")) != "" {
		return "", errors.New("invalid idempotency_key")
	}
	return integrations.Digest(req.RunID + "|" + req.Node.ID + "|" + strconv.Itoa(req.LoopIteration))[:48], nil
}

func bookingScope(req workflow.HandlerRequest) string {
	scope := strings.TrimSpace(renderString(req, "scope"))
	if scope == "" {
		scope = req.RunID
	}
	if !bookingScopePattern.MatchString(scope) {
		return integrations.Digest(scope)[:32]
	}
	return scope
}

func bookingReservationNodeHandler(ctx context.Context, req workflow.HandlerRequest) (workflow.HandlerResult, error) {
	if !req.Permissions.AllowExternalMutations || !req.Permissions.RequireApproval || req.ReadOnly {
		return workflow.HandlerResult{}, nodeError("permission", "booking mutations require external mutation permission and approval", false, nil)
	}
	action := stringConfig(req.Node.Config, "action")
	if action != "create" && action != "cancel" && action != "reschedule" {
		return workflow.HandlerResult{}, nodeError("validation", "booking reservation action must be create, cancel or reschedule", false, nil)
	}
	key, err := bookingIdempotencyKey(req)
	if err != nil {
		return workflow.HandlerResult{}, nodeError("validation", err.Error(), false, err)
	}
	registry, err := bookingWorkspaceRegistry(ctx, req)
	if err != nil {
		return workflow.HandlerResult{}, err
	}
	switch action {
	case "create":
		providerID, selectErr := booking.SelectProvider(registry, renderString(req, "provider_id"))
		if selectErr != nil {
			return workflow.HandlerResult{}, nodeError("configuration", selectErr.Error(), false, selectErr)
		}
		start, err := renderedTime(req, "slot_start", true)
		if err != nil {
			return workflow.HandlerResult{}, nodeError("validation", err.Error(), false, err)
		}
		end, err := renderedTime(req, "slot_end", true)
		if err != nil {
			return workflow.HandlerResult{}, nodeError("validation", err.Error(), false, err)
		}
		party, err := renderedInt(req, "party_size", 1, 1, 100)
		if err != nil {
			return workflow.HandlerResult{}, nodeError("validation", err.Error(), false, err)
		}
		request := booking.ReservationRequest{
			Workspace: workspaceOf(req), ProviderID: providerID, Scope: bookingScope(req),
			ServiceID: renderString(req, "service_id"), SlotStart: start, SlotEnd: end,
			PartySize: party, IdempotencyKey: key,
		}
		if err := request.Validate(); err != nil {
			return workflow.HandlerResult{}, nodeError("validation", "invalid booking reservation request", false, err)
		}
		if req.DryRun {
			return workflow.HandlerResult{Output: map[string]any{
				"dry_run": true, "provider_id": providerID, "action": "create", "confirmed": false,
			}}, nil
		}
		reservation, err := booking.CreateReservation(ctx, registry, providerID, request)
		if err != nil {
			metadata := map[string]any{"provider_id": providerID, "action": "create"}
			if auditMetadata := recordBookingNodeAudit(ctx, req, "booking.reservation.create", booking.Reservation{ProviderID: providerID}, true); auditMetadata["audit_warning"] != nil {
				metadata["audit_warning"] = true
			}
			return workflow.HandlerResult{Metadata: metadata}, bookingNodeError(err, false)
		}
		metadata := recordBookingNodeAudit(ctx, req, "booking.reservation.create", reservation, false)
		return workflow.HandlerResult{Output: map[string]any{
			"reservation": reservationOutput(reservation), "action": "create",
			"confirmed": reservation.Status == "confirmed",
		}, Metadata: metadata}, nil
	case "cancel":
		id := renderString(req, "reservation_id")
		if id == "" {
			return workflow.HandlerResult{}, nodeError("validation", "reservation_id required", false, nil)
		}
		if req.DryRun {
			if _, err := booking.GetReservation(ctx, workspaceOf(req), id); err != nil {
				return workflow.HandlerResult{}, nodeError("booking", "reservation not found in this workspace", false, err)
			}
			return workflow.HandlerResult{Output: map[string]any{"dry_run": true, "action": "cancel", "reservation_id": id}}, nil
		}
		reservation, err := booking.CancelReservation(ctx, registry, workspaceOf(req), id, booking.CancelRequest{IdempotencyKey: key})
		if err != nil {
			return workflow.HandlerResult{}, bookingNodeError(err, false)
		}
		metadata := recordBookingNodeAudit(ctx, req, "booking.reservation.cancel", reservation, false)
		return workflow.HandlerResult{Output: map[string]any{
			"reservation": reservationOutput(reservation), "action": "cancel",
		}, Metadata: metadata}, nil
	case "reschedule":
		id := renderString(req, "reservation_id")
		if id == "" {
			return workflow.HandlerResult{}, nodeError("validation", "reservation_id required", false, nil)
		}
		start, err := renderedTime(req, "slot_start", true)
		if err != nil {
			return workflow.HandlerResult{}, nodeError("validation", err.Error(), false, err)
		}
		end, err := renderedTime(req, "slot_end", true)
		if err != nil {
			return workflow.HandlerResult{}, nodeError("validation", err.Error(), false, err)
		}
		if req.DryRun {
			if _, err := booking.GetReservation(ctx, workspaceOf(req), id); err != nil {
				return workflow.HandlerResult{}, nodeError("booking", "reservation not found in this workspace", false, err)
			}
			return workflow.HandlerResult{Output: map[string]any{"dry_run": true, "action": "reschedule", "reservation_id": id}}, nil
		}
		reservation, err := booking.RescheduleReservation(ctx, registry, workspaceOf(req), id, booking.RescheduleRequest{
			SlotStart: start, SlotEnd: end, IdempotencyKey: key,
		})
		if err != nil {
			return workflow.HandlerResult{}, bookingNodeError(err, false)
		}
		metadata := recordBookingNodeAudit(ctx, req, "booking.reservation.reschedule", reservation, false)
		return workflow.HandlerResult{Output: map[string]any{
			"reservation": reservationOutput(reservation), "action": "reschedule",
		}, Metadata: metadata}, nil
	}
	return workflow.HandlerResult{}, nodeError("validation", "unsupported booking reservation action", false, nil)
}

func registerBookingHandlers(engine *workflow.Engine) {
	if engine == nil {
		return
	}
	engine.RegisterHandler("booking_query", bookingQueryNodeHandler)
	engine.RegisterHandler("booking_reservation", bookingReservationNodeHandler)
}
