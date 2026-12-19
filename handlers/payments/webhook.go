package payments

import (
	"encoding/json"
	"io"
	"net/http"
	"time"

	"app/services"
	"app/services/observability"
	paymentsvc "app/services/payments"
	"app/services/runtimeoptions"
)

func write(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

// StripeWebhook verifies raw provider signatures before applying any payment
// state. Replays are idempotent; mismatched amounts/currencies are rejected.
func StripeWebhook(w http.ResponseWriter, r *http.Request) {
	if !services.From(r.Context()).Features.PaymentEnabled {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		write(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	secret := runtimeoptions.Get("CHICHI_STRIPE_WEBHOOK_SECRET")
	if len(secret) < 16 {
		write(w, http.StatusServiceUnavailable, map[string]string{"error": "payment webhook not configured"})
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 2*1024*1024+1))
	if err != nil || len(body) > 2*1024*1024 {
		write(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "payload too large"})
		return
	}
	event, outcome, err := paymentsvc.ProcessStripeWebhook(r.Context(), "default", secret, r.Header.Get("Stripe-Signature"), body, time.Now().UTC())
	auditOutcome := "success"
	if err != nil {
		auditOutcome = "failure"
	}
	_ = observability.RecordAudit(r.Context(), observability.AuditEvent{
		Workspace: "default", Actor: "stripe_webhook", Action: "payment.webhook", ResourceType: "payment",
		ResourceID: event.CheckoutSessionID, Outcome: auditOutcome, Details: map[string]any{"event_type": event.Type, "outcome": outcome, "paid": event.Paid},
	})
	if err != nil {
		status := http.StatusBadRequest
		if outcome == "amount_mismatch" || outcome == "currency_mismatch" {
			status = http.StatusConflict
		}
		write(w, status, map[string]string{"error": err.Error(), "outcome": outcome})
		return
	}
	write(w, http.StatusOK, map[string]string{"outcome": outcome})
}
