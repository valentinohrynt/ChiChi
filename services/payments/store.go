package payments

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/crypt"
	"go.laravel.com/db"
)

func paymentID(prefix string) string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return prefix + "_" + hex.EncodeToString([]byte(time.Now().UTC().Format(time.RFC3339Nano)))
	}
	return prefix + "_" + hex.EncodeToString(b)
}

type paymentRow struct {
	Ciphertext string `db:"ciphertext"`
}

func savePaymentLink(ctx context.Context, link PaymentLink) error {
	if link.ID == "" {
		link.ID = paymentID("pay")
	}
	raw, err := json.Marshal(link)
	if err != nil || len(raw) > 128*1024 {
		return errors.New("payment link too large")
	}
	sealed, err := crypt.EncryptString(ctx, string(raw))
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	if link.CreatedAt.IsZero() {
		link.CreatedAt = now
	}
	link.UpdatedAt = now
	raw, _ = json.Marshal(link)
	sealed, _ = crypt.EncryptString(ctx, string(raw))
	exists, err := db.SelectOne[int64](ctx, "select count(*) from chichi_payment_links where id=?", link.ID)
	if err != nil {
		return err
	}
	if exists == 0 {
		_, err = db.Exec(ctx, "insert into chichi_payment_links (id,workspace,provider,provider_ref,reference,amount_minor,currency,status,idempotency_key,ciphertext,created_at,updated_at) values (?,?,?,?,?,?,?,?,?,?,?,?)",
			link.ID, link.Workspace, link.Provider, link.ProviderRef, link.Reference, link.AmountMinor, link.Currency, link.Status, link.IdempotencyKey, sealed, link.CreatedAt, link.UpdatedAt)
		return err
	}
	_, err = db.Exec(ctx, "update chichi_payment_links set provider_ref=?,reference=?,amount_minor=?,currency=?,status=?,ciphertext=?,updated_at=? where id=?",
		link.ProviderRef, link.Reference, link.AmountMinor, link.Currency, link.Status, sealed, link.UpdatedAt, link.ID)
	return err
}

func decodePaymentLink(ctx context.Context, sealed string) (PaymentLink, error) {
	raw, err := crypt.DecryptString(ctx, sealed)
	if err != nil {
		return PaymentLink{}, err
	}
	var link PaymentLink
	if err := json.Unmarshal([]byte(raw), &link); err != nil {
		return PaymentLink{}, errors.New("payment record corrupted")
	}
	return link, nil
}

func GetPayment(ctx context.Context, workspace, providerRef string) (PaymentLink, error) {
	row, err := db.SelectOne[paymentRow](ctx, "select ciphertext from chichi_payment_links where workspace=? and provider_ref=?", workspace, providerRef)
	if err != nil {
		return PaymentLink{}, errors.New("payment not found")
	}
	return decodePaymentLink(ctx, row.Ciphertext)
}

func ListPayments(ctx context.Context, workspace string, limit int) ([]PaymentLink, error) {
	if strings.TrimSpace(workspace) == "" {
		workspace = "default"
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := db.Select[paymentRow](ctx, "select ciphertext from chichi_payment_links where workspace=? order by created_at desc,id desc limit ?", workspace, limit)
	if err != nil {
		return nil, err
	}
	out := make([]PaymentLink, 0, len(rows))
	for _, row := range rows {
		link, err := decodePaymentLink(ctx, row.Ciphertext)
		if err != nil {
			return nil, err
		}
		out = append(out, link)
	}
	return out, nil
}

func ListRefunds(ctx context.Context, workspace string, limit int) ([]Refund, error) {
	if strings.TrimSpace(workspace) == "" {
		workspace = "default"
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	type refundRow struct {
		ID          string    `db:"id"`
		ProviderRef string    `db:"provider_refund_ref"`
		PaymentRef  string    `db:"payment_ref"`
		AmountMinor int64     `db:"amount_minor"`
		Currency    string    `db:"currency"`
		Status      string    `db:"status"`
		Idempotency string    `db:"idempotency_key"`
		Provider    string    `db:"provider"`
		CreatedAt   time.Time `db:"created_at"`
	}
	rows, err := db.Select[refundRow](ctx, "select id,workspace,provider,provider_refund_ref,payment_ref,amount_minor,currency,status,idempotency_key,created_at from chichi_refund_records where workspace=? order by created_at desc,id desc limit ?", workspace, limit)
	if err != nil {
		return nil, err
	}
	out := make([]Refund, 0, len(rows))
	for _, row := range rows {
		out = append(out, Refund{ID: row.ID, Provider: row.Provider, ProviderRef: row.ProviderRef, PaymentRef: row.PaymentRef, AmountMinor: row.AmountMinor, Currency: row.Currency, Status: row.Status, IdempotencyKey: row.Idempotency, CreatedAt: row.CreatedAt})
	}
	return out, nil
}

// CreatePaymentLinkService persists and reuses an idempotent provider link. It
// never calls the provider twice for the same workspace/provider/key.
func CreatePaymentLinkService(ctx context.Context, registry *Registry, providerID string, request PaymentRequest) (PaymentLink, error) {
	if registry == nil {
		return PaymentLink{}, errors.New("payment registry required")
	}
	if err := request.Validate(); err != nil {
		return PaymentLink{}, err
	}
	request.Currency = strings.ToUpper(request.Currency)
	if request.Workspace == "" {
		request.Workspace = "default"
	}
	provider, err := registry.Get(providerID)
	if err != nil {
		return PaymentLink{}, err
	}
	lockKey := "chichi:payment:" + request.Workspace + ":" + providerID + ":" + request.IdempotencyKey
	var result PaymentLink
	acquired, err := cache.Lock(lockKey, 30*time.Second).Run(ctx, func(ctx context.Context) error {
		rows, err := db.Select[paymentRow](ctx, "select ciphertext from chichi_payment_links where workspace=? and provider=? and idempotency_key=?", request.Workspace, providerID, request.IdempotencyKey)
		if err != nil {
			return err
		}
		if len(rows) == 1 {
			existing, err := decodePaymentLink(ctx, rows[0].Ciphertext)
			if err != nil {
				return err
			}
			if existing.AmountMinor != request.AmountMinor || !strings.EqualFold(existing.Currency, request.Currency) || existing.Reference != request.Reference {
				return errors.New("idempotency key reused with different payment parameters")
			}
			result = existing
			return nil
		}
		link, err := provider.CreatePaymentLink(ctx, request)
		if err != nil {
			return err
		}
		if link.AmountMinor != request.AmountMinor || !strings.EqualFold(link.Currency, request.Currency) || link.ProviderRef == "" || link.URL == "" {
			return errors.New("provider returned invalid payment link")
		}
		link.ID, link.Workspace, link.Provider, link.Reference, link.IdempotencyKey = paymentID("pay"), request.Workspace, providerID, request.Reference, request.IdempotencyKey
		link.CreatedAt = time.Now().UTC()
		if err := savePaymentLink(ctx, link); err != nil {
			return err
		}
		result = link
		return nil
	})
	if err != nil {
		return PaymentLink{}, err
	}
	if !acquired {
		return PaymentLink{}, errors.New("payment creation busy")
	}
	return result, nil
}

// SyncPaymentState polls the provider and only marks Paid from provider API
// state; a browser redirect is never used as payment proof.
func SyncPaymentState(ctx context.Context, registry *Registry, workspace, providerID, providerRef string) (PaymentState, PaymentLink, error) {
	if registry == nil {
		return PaymentState{}, PaymentLink{}, errors.New("payment registry required")
	}
	provider, err := registry.Get(providerID)
	if err != nil {
		return PaymentState{}, PaymentLink{}, err
	}
	link, err := GetPayment(ctx, workspace, providerRef)
	if err != nil {
		return PaymentState{}, PaymentLink{}, err
	}
	state, err := provider.GetPaymentState(ctx, providerRef)
	if err != nil {
		return PaymentState{}, link, err
	}
	if state.ProviderRef != link.ProviderRef || state.AmountMinor != link.AmountMinor || !strings.EqualFold(state.Currency, link.Currency) {
		return state, link, errors.New("payment provider state verification mismatch")
	}
	updated := link
	updated.PaymentStatus = state.PaymentStatus
	if state.Paid {
		updated.Status = "paid"
	} else if state.Status == "expired" {
		updated.Status = "expired"
	} else if state.Status == "open" && updated.Status == "created" {
		updated.Status = "created"
	}
	if updated.Status != link.Status || updated.PaymentStatus != link.PaymentStatus {
		if err := savePaymentLink(ctx, updated); err != nil {
			return state, updated, err
		}
	}
	return state, updated, nil
}

func RefundPaymentService(ctx context.Context, registry *Registry, providerID string, request RefundRequest) (Refund, error) {
	if registry == nil || request.Workspace == "" || !idempotencyPattern.MatchString(request.IdempotencyKey) || !referencePattern.MatchString(request.PaymentRef) {
		return Refund{}, errors.New("invalid refund request")
	}
	provider, err := registry.Get(providerID)
	if err != nil {
		return Refund{}, err
	}
	lockKey := "chichi:refund:" + request.Workspace + ":" + providerID + ":" + request.IdempotencyKey
	var result Refund
	acquired, err := cache.Lock(lockKey, 30*time.Second).Run(ctx, func(ctx context.Context) error {
		type refundRow struct {
			ID          string    `db:"id"`
			ProviderRef string    `db:"provider_refund_ref"`
			PaymentRef  string    `db:"payment_ref"`
			AmountMinor int64     `db:"amount_minor"`
			Currency    string    `db:"currency"`
			Status      string    `db:"status"`
			Idempotency string    `db:"idempotency_key"`
			CreatedAt   time.Time `db:"created_at"`
		}
		rows, err := db.Select[refundRow](ctx, "select id,provider_refund_ref,payment_ref,amount_minor,currency,status,idempotency_key,created_at from chichi_refund_records where workspace=? and provider=? and idempotency_key=?", request.Workspace, providerID, request.IdempotencyKey)
		if err != nil {
			return err
		}
		if len(rows) == 1 {
			row := rows[0]
			result = Refund{ID: row.ID, Provider: providerID, ProviderRef: row.ProviderRef, PaymentRef: row.PaymentRef, AmountMinor: row.AmountMinor, Currency: row.Currency, Status: row.Status, IdempotencyKey: row.Idempotency, CreatedAt: row.CreatedAt}
			return nil
		}
		payment, err := GetPayment(ctx, request.Workspace, request.PaymentRef)
		if err != nil {
			return err
		}
		if payment.Status != "paid" {
			return errors.New("only provider-verified paid payments can be refunded")
		}
		refund, err := provider.Refund(ctx, request, payment)
		if err != nil {
			return err
		}
		refund.ID, refund.Provider = paymentID("refund"), providerID
		refund.CreatedAt = time.Now().UTC()
		_, err = db.Exec(ctx, "insert into chichi_refund_records (id,workspace,provider,provider_refund_ref,payment_ref,amount_minor,currency,status,idempotency_key,created_at,updated_at) values (?,?,?,?,?,?,?,?,?,?,?)",
			refund.ID, request.Workspace, providerID, refund.ProviderRef, refund.PaymentRef, refund.AmountMinor, refund.Currency, refund.Status, refund.IdempotencyKey, refund.CreatedAt, refund.CreatedAt)
		if err != nil {
			return err
		}
		result = refund
		return nil
	})
	if err != nil {
		return Refund{}, err
	}
	if !acquired {
		return Refund{}, errors.New("refund busy")
	}
	return result, nil
}

// ApplyStripeEvent applies an already signature-verified event idempotently.
// Amount/currency mismatches never update the payment status.
func ApplyStripeEvent(ctx context.Context, workspace, provider string, event StripeEvent) (string, error) {
	if workspace == "" || provider == "" || event.ID == "" || event.Type == "" {
		return "", errors.New("invalid payment event")
	}
	rawEvent, _ := json.Marshal(event)
	sealedEvent, err := crypt.EncryptString(ctx, string(rawEvent))
	if err != nil {
		return "", err
	}
	outcome := "ignored"
	var outcomeErr error
	err = db.Transaction(ctx, func(ctx context.Context) error {
		existing, err := db.SelectOne[string](ctx, "select result from chichi_payment_events where event_id=?", event.ID)
		if err == nil && existing != "" {
			outcome = "duplicate"
			return nil
		}
		if event.CheckoutSessionID != "" {
			rows, err := db.Select[paymentRow](ctx, "select ciphertext from chichi_payment_links where workspace=? and provider=? and provider_ref=?", workspace, provider, event.CheckoutSessionID)
			if err != nil {
				return err
			}
			if len(rows) != 1 {
				outcome = "unknown_payment"
			} else {
				link, err := decodePaymentLink(ctx, rows[0].Ciphertext)
				if err != nil {
					return err
				}
				switch event.Type {
				case "checkout.session.completed", "checkout.session.async_payment_succeeded":
					if !event.Paid {
						outcome = "unpaid"
					} else if event.AmountMinor != link.AmountMinor {
						outcome = "amount_mismatch"
					} else if !strings.EqualFold(event.Currency, link.Currency) {
						outcome = "currency_mismatch"
					} else {
						link.Status, link.PaymentStatus, link.UpdatedAt = "paid", "paid", time.Now().UTC()
						if err := savePaymentLink(ctx, link); err != nil {
							return err
						}
						outcome = "paid"
					}
				case "checkout.session.async_payment_failed", "checkout.session.expired":
					if link.Status == "created" {
						link.Status, link.UpdatedAt = "expired", time.Now().UTC()
						if err := savePaymentLink(ctx, link); err != nil {
							return err
						}
						outcome = "expired"
					}
				default:
					outcome = "ignored"
				}
			}
		}
		_, err = db.Exec(ctx, "insert into chichi_payment_events (workspace,provider,event_id,event_type,provider_ref,amount_minor,currency,result,ciphertext,created_at) values (?,?,?,?,?,?,?,?,?,?)",
			workspace, provider, event.ID, event.Type, event.CheckoutSessionID, event.AmountMinor, strings.ToUpper(event.Currency), outcome, sealedEvent, time.Now().UTC())
		return err
	})
	if err != nil {
		return "", err
	}
	if outcome == "amount_mismatch" || outcome == "currency_mismatch" {
		outcomeErr = errors.New("verified payment event does not match recorded amount or currency")
	}
	return outcome, outcomeErr
}

// ProcessStripeWebhook verifies the webhook signature before parsing or
// mutating any payment state, then applies the event idempotently.
func ProcessStripeWebhook(ctx context.Context, workspace, webhookSecret, signatureHeader string, body []byte, now time.Time) (StripeEvent, string, error) {
	if err := VerifyStripeSignature(webhookSecret, signatureHeader, body, now, 5*time.Minute); err != nil {
		return StripeEvent{}, "", err
	}
	event, err := ParseStripeEvent(body)
	if err != nil {
		return event, "", err
	}
	outcome, err := ApplyStripeEvent(ctx, workspace, "stripe", event)
	return event, outcome, err
}
