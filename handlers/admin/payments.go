package admin

import (
	"strings"

	"app/services"
	"app/services/operators"
	"app/services/payments"
	"app/services/runtimeoptions"

	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

func paymentRegistry() (*payments.Registry, error) {
	apiKey := strings.TrimSpace(runtimeoptions.Get("CHICHI_STRIPE_API_KEY"))
	if apiKey == "" {
		apiKey = strings.TrimSpace(runtimeoptions.Get("CHICHI_PAYMENT_API_KEY"))
	}
	provider, err := payments.NewStripeProvider(payments.StripeConfig{
		APIKey: apiKey, BaseURL: strings.TrimSpace(runtimeoptions.Get("CHICHI_STRIPE_BASE_URL")),
	})
	if err != nil {
		return nil, err
	}
	registry := payments.NewRegistry()
	if err := registry.Register(provider); err != nil {
		return nil, err
	}
	return registry, nil
}

func PaymentsIndex(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	if !services.From(r).Features.PaymentEnabled {
		return inertia.Render("Payments", inertia.Props{"role": "admin", "enabled": false, "configured": false, "webhook_configured": false, "payments": []any{}, "refunds": []any{}})
	}
	links, err := payments.ListPayments(r, "default", 100)
	if err != nil {
		return web.Abort(503)
	}
	refunds, err := payments.ListRefunds(r, "default", 100)
	if err != nil {
		return web.Abort(503)
	}
	_, providerErr := paymentRegistry()
	webhookConfigured := len(strings.TrimSpace(runtimeoptions.Get("CHICHI_STRIPE_WEBHOOK_SECRET"))) >= 16
	errorText := ""
	if providerErr != nil {
		errorText = providerErr.Error()
	}
	return inertia.Render("Payments", inertia.Props{
		"role": "admin", "enabled": true, "configured": providerErr == nil, "config_error": errorText,
		"webhook_configured": webhookConfigured, "payments": links, "refunds": refunds,
	})
}

func PaymentsAction(r *web.Request) *web.Response {
	if operators.Role(r) != "admin" {
		return web.Abort(403)
	}
	if !services.From(r).Features.PaymentEnabled {
		return web.JSON(map[string]string{"error": "Payments are disabled."}).WithStatus(404)
	}
	var f struct {
		Action         string `json:"action"`
		Reference      string `json:"reference"`
		AmountMinor    int64  `json:"amount_minor"`
		Currency       string `json:"currency"`
		Description    string `json:"description"`
		SuccessURL     string `json:"success_url"`
		CancelURL      string `json:"cancel_url"`
		IdempotencyKey string `json:"idempotency_key"`
		ProviderRef    string `json:"provider_ref"`
		RefundAmount   int64  `json:"refund_amount_minor"`
		Reason         string `json:"reason"`
		Confirmation   string `json:"confirmation"`
	}
	if r.BindInto(&f) != nil || len(f.Description) > 500 || len(f.Reason) > 200 || len(f.ProviderRef) > 191 {
		return web.JSON(map[string]string{"error": "Invalid payment request."}).WithStatus(422)
	}
	registry, err := paymentRegistry()
	if err != nil {
		return web.JSON(map[string]string{"error": "Stripe payment provider is not configured."}).WithStatus(503)
	}
	switch f.Action {
	case "create":
		link, err := payments.CreatePaymentLinkService(r, registry, "stripe", payments.PaymentRequest{
			Workspace: "default", Reference: f.Reference, AmountMinor: f.AmountMinor, Currency: f.Currency,
			Description: f.Description, SuccessURL: f.SuccessURL, CancelURL: f.CancelURL,
			IdempotencyKey: strings.TrimSpace(f.IdempotencyKey),
		})
		if err != nil {
			return web.JSON(map[string]string{"error": err.Error()}).WithStatus(422)
		}
		if err := recordAudit(r, "payment.link.create", "payment", link.ID, "success", map[string]any{"reference": link.Reference, "amount_minor": link.AmountMinor, "currency": link.Currency, "provider_ref": link.ProviderRef}); err != nil {
			return web.JSON(map[string]any{"error": "Payment link created but audit logging failed.", "link": link}).WithStatus(503)
		}
		return web.JSON(map[string]any{"link": link})
	case "sync":
		if strings.TrimSpace(f.ProviderRef) == "" {
			return web.JSON(map[string]string{"error": "Provider reference required."}).WithStatus(422)
		}
		state, link, err := payments.SyncPaymentState(r, registry, "default", "stripe", f.ProviderRef)
		if err != nil {
			return web.JSON(map[string]string{"error": err.Error()}).WithStatus(422)
		}
		if err := recordAudit(r, "payment.state.sync", "payment", link.ID, "success", map[string]any{"provider_ref": f.ProviderRef, "status": link.Status, "paid": state.Paid}); err != nil {
			return web.JSON(map[string]any{"error": "Payment state synced but audit logging failed.", "state": state, "link": link}).WithStatus(503)
		}
		return web.JSON(map[string]any{"state": state, "link": link})
	case "refund":
		if f.Confirmation != "REFUND" || strings.TrimSpace(f.ProviderRef) == "" {
			return web.JSON(map[string]string{"error": "Type REFUND confirmation and provide provider reference."}).WithStatus(422)
		}
		refund, err := payments.RefundPaymentService(r, registry, "stripe", payments.RefundRequest{
			Workspace: "default", PaymentRef: f.ProviderRef, AmountMinor: f.RefundAmount,
			Reason: strings.TrimSpace(f.Reason), IdempotencyKey: strings.TrimSpace(f.IdempotencyKey),
		})
		if err != nil {
			return web.JSON(map[string]string{"error": err.Error()}).WithStatus(422)
		}
		if err := recordAudit(r, "payment.refund", "payment", refund.PaymentRef, "success", map[string]any{"refund_id": refund.ID, "amount_minor": refund.AmountMinor, "currency": refund.Currency}); err != nil {
			return web.JSON(map[string]any{"error": "Refund completed but audit logging failed.", "refund": refund}).WithStatus(503)
		}
		return web.JSON(map[string]any{"refund": refund})
	default:
		return web.JSON(map[string]string{"error": "Unsupported payment action."}).WithStatus(422)
	}
}
