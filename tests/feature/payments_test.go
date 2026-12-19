package feature_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"app/services/payments"
	"app/tests"
)

type roundTripFuncPayment func(*http.Request) (*http.Response, error)

func (f roundTripFuncPayment) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func signPayment(secret string, timestamp int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(timestamp, 10) + "."))
	mac.Write(body)
	return fmt.Sprintf("t=%d,v1=%s", timestamp, hex.EncodeToString(mac.Sum(nil)))
}

func TestPaymentIdempotencyWebhookVerificationAndRefund(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	createCalls, refundCalls := 0, 0
	provider, err := payments.NewStripeProvider(payments.StripeConfig{APIKey: "sk_test_123", Transport: roundTripFuncPayment(func(r *http.Request) (*http.Response, error) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/checkout/sessions") && r.Method == http.MethodPost:
			createCalls++
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"id":"cs_1","url":"https://checkout.stripe.com/c/pay/cs_1","amount_total":5000,"currency":"idr","status":"open","payment_status":"unpaid","client_reference_id":"order-1"}`))}, nil
		case strings.HasSuffix(r.URL.Path, "/checkout/sessions/cs_1") && r.Method == http.MethodGet:
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"id":"cs_1","amount_total":5000,"currency":"idr","status":"complete","payment_status":"paid","payment_intent":"pi_1"}`))}, nil
		case strings.HasSuffix(r.URL.Path, "/refunds"):
			refundCalls++
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(`{"id":"re_1","status":"succeeded","amount":2000,"currency":"idr"}`))}, nil
		default:
			t.Fatalf("unexpected provider call %s %s", r.Method, r.URL.Path)
			return nil, io.EOF
		}
	})})
	if err != nil {
		t.Fatal(err)
	}
	registry := payments.NewRegistry()
	if err := registry.Register(provider); err != nil {
		t.Fatal(err)
	}
	request := payments.PaymentRequest{Workspace: "default", Reference: "order-1", AmountMinor: 5000, Currency: "IDR", Description: "Order 1", SuccessURL: "https://shop.example/ok", CancelURL: "https://shop.example/cancel", IdempotencyKey: "idem-1"}
	link, err := payments.CreatePaymentLinkService(ctx, registry, "stripe", request)
	if err != nil || link.ProviderRef != "cs_1" || createCalls != 1 {
		t.Fatalf("create link: %#v %v calls=%d", link, err, createCalls)
	}
	again, err := payments.CreatePaymentLinkService(ctx, registry, "stripe", request)
	if err != nil || again.ID != link.ID || createCalls != 1 {
		t.Fatalf("idempotent replay called provider: %#v %v calls=%d", again, err, createCalls)
	}
	changed := request
	changed.AmountMinor = 6000
	if _, err := payments.CreatePaymentLinkService(ctx, registry, "stripe", changed); err == nil {
		t.Fatal("idempotency key reused with different amount")
	}
	// Valid webhook marks paid only after signature and amount verification.
	secret := "whsec_test_0123456789abcdef"
	now := time.Unix(1_800_000_000, 0)
	body := []byte(`{"id":"evt_1","type":"checkout.session.completed","data":{"object":{"id":"cs_1","object":"checkout.session","status":"complete","payment_status":"paid","amount_total":5000,"currency":"idr","payment_intent":"pi_1","client_reference_id":"order-1"}}}`)
	if _, _, err := payments.ProcessStripeWebhook(ctx, "default", secret, "t=1,v1=bad", body, now); err == nil {
		t.Fatal("invalid webhook signature accepted")
	}
	event, outcome, err := payments.ProcessStripeWebhook(ctx, "default", secret, signPayment(secret, now.Unix(), body), body, now)
	if err != nil || !event.Paid || outcome != "paid" {
		t.Fatalf("verified webhook: %#v %q %v", event, outcome, err)
	}
	paid, err := payments.GetPayment(ctx, "default", "cs_1")
	if err != nil || paid.Status != "paid" || paid.PaymentStatus != "paid" {
		t.Fatalf("payment after webhook: %#v %v", paid, err)
	}
	// Replay is idempotent and never applies twice.
	if _, outcome, err := payments.ProcessStripeWebhook(ctx, "default", secret, signPayment(secret, now.Unix(), body), body, now); err != nil || outcome != "duplicate" {
		t.Fatalf("webhook replay: %q %v", outcome, err)
	}
	// Provider-reported state can sync, but a mismatch is rejected.
	state, synced, err := payments.SyncPaymentState(ctx, registry, "default", "stripe", "cs_1")
	if err != nil || !state.Paid || synced.Status != "paid" {
		t.Fatalf("sync state: %#v %#v %v", state, synced, err)
	}
	// Refund is idempotent and only allowed for verified paid payments.
	refundReq := payments.RefundRequest{Workspace: "default", PaymentRef: "cs_1", AmountMinor: 2000, IdempotencyKey: "refund-1"}
	refund, err := payments.RefundPaymentService(ctx, registry, "stripe", refundReq)
	if err != nil || refund.ProviderRef != "re_1" || refundCalls != 1 {
		t.Fatalf("refund: %#v %v calls=%d", refund, err, refundCalls)
	}
	if _, err := payments.RefundPaymentService(ctx, registry, "stripe", refundReq); err != nil || refundCalls != 1 {
		t.Fatalf("refund replay: %v calls=%d", err, refundCalls)
	}
	// An event with a tampered amount is recorded but cannot mark paid.
	body2 := []byte(`{"id":"evt_2","type":"checkout.session.completed","data":{"object":{"id":"cs_1","object":"checkout.session","status":"complete","payment_status":"paid","amount_total":1,"currency":"idr"}}}`)
	_, outcome, err = payments.ProcessStripeWebhook(ctx, "default", secret, signPayment(secret, now.Unix(), body2), body2, now)
	if err == nil || outcome != "amount_mismatch" {
		t.Fatalf("amount mismatch: %q %v", outcome, err)
	}
}
