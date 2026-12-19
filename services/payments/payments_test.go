package payments

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func signStripe(secret string, timestamp int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(timestamp, 10) + "."))
	mac.Write(body)
	return fmt.Sprintf("t=%d,v1=%s", timestamp, hex.EncodeToString(mac.Sum(nil)))
}

func TestStripeSignatureAndEventParsing(t *testing.T) {
	secret := "whsec_test_0123456789abcdef"
	body := []byte(`{"id":"evt_1","type":"checkout.session.completed","data":{"object":{"id":"cs_1","object":"checkout.session","status":"complete","payment_status":"paid","amount_total":5000,"currency":"idr","payment_intent":"pi_1","client_reference_id":"order-1"}}}`)
	now := time.Unix(1_800_000_000, 0)
	header := signStripe(secret, now.Unix(), body)
	if err := VerifyStripeSignature(secret, header, body, now, 5*time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := VerifyStripeSignature(secret, header, append([]byte("x"), body...), now, 5*time.Minute); err == nil {
		t.Fatal("tampered body verified")
	}
	if err := VerifyStripeSignature(secret, header, body, now.Add(6*time.Minute), 5*time.Minute); err == nil {
		t.Fatal("expired signature verified")
	}
	if err := VerifyStripeSignature(secret, "t=bad,v1=abc", body, now, 5*time.Minute); err == nil {
		t.Fatal("malformed signature verified")
	}
	event, err := ParseStripeEvent(body)
	if err != nil || !event.Paid || event.CheckoutSessionID != "cs_1" || event.AmountMinor != 5000 || event.Currency != "IDR" || event.Reference != "order-1" {
		t.Fatalf("event: %#v %v", event, err)
	}
	unpaid := []byte(strings.Replace(string(body), `"payment_status":"paid"`, `"payment_status":"unpaid"`, 1))
	event, _ = ParseStripeEvent(unpaid)
	if event.Paid {
		t.Fatal("unpaid event marked paid")
	}
	if _, err := ParseStripeEvent([]byte(`{"id":""}`)); err == nil {
		t.Fatal("invalid event accepted")
	}
}

func TestStripeProviderCreateStateRefund(t *testing.T) {
	calls := 0
	provider, err := NewStripeProvider(StripeConfig{APIKey: "sk_test_123", Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Header.Get("Authorization") != "Bearer sk_test_123" {
			t.Fatal("Stripe auth header missing")
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "/checkout/sessions") && r.Method == http.MethodPost:
			if r.Header.Get("Idempotency-Key") != "idem-1" {
				t.Fatal("idempotency header missing")
			}
			raw, _ := io.ReadAll(r.Body)
			form, _ := url.ParseQuery(string(raw))
			if form.Get("line_items[0][price_data][unit_amount]") != "5000" || form.Get("line_items[0][price_data][currency]") != "idr" {
				t.Fatalf("checkout form: %v", form)
			}
			return jsonResponse(200, `{"id":"cs_1","url":"https://checkout.stripe.com/c/pay/cs_1","amount_total":5000,"currency":"idr","status":"open","payment_status":"unpaid","client_reference_id":"order-1"}`), nil
		case strings.HasSuffix(r.URL.Path, "/checkout/sessions/cs_1") && r.Method == http.MethodGet:
			return jsonResponse(200, `{"id":"cs_1","amount_total":5000,"currency":"idr","status":"complete","payment_status":"paid","payment_intent":"pi_1"}`), nil
		case strings.HasSuffix(r.URL.Path, "/refunds") && r.Method == http.MethodPost:
			raw, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(raw), "payment_intent=pi_1") {
				t.Fatalf("refund form: %s", raw)
			}
			return jsonResponse(200, `{"id":"re_1","status":"succeeded","amount":2000,"currency":"idr"}`), nil
		default:
			t.Fatalf("unexpected Stripe request %s %s", r.Method, r.URL.Path)
			return nil, io.EOF
		}
	})})
	if err != nil {
		t.Fatal(err)
	}
	request := PaymentRequest{Workspace: "default", Reference: "order-1", AmountMinor: 5000, Currency: "idr", Description: "Order 1", SuccessURL: "https://shop.example/ok", CancelURL: "https://shop.example/cancel", IdempotencyKey: "idem-1"}
	link, err := provider.CreatePaymentLink(context.Background(), request)
	if err != nil || link.ProviderRef != "cs_1" || link.AmountMinor != 5000 || link.Currency != "IDR" || link.Status != "created" {
		t.Fatalf("link: %#v %v", link, err)
	}
	state, err := provider.GetPaymentState(context.Background(), "cs_1")
	if err != nil || !state.Paid || state.PaymentIntentID != "pi_1" {
		t.Fatalf("state: %#v %v", state, err)
	}
	refund, err := provider.Refund(context.Background(), RefundRequest{Workspace: "default", PaymentRef: "cs_1", AmountMinor: 2000, IdempotencyKey: "refund-1"}, PaymentLink{ProviderRef: "cs_1", AmountMinor: 5000, Currency: "IDR"})
	if err != nil || refund.ProviderRef != "re_1" || refund.AmountMinor != 2000 {
		t.Fatalf("refund: %#v %v", refund, err)
	}
	if calls != 4 {
		t.Fatalf("calls: %d", calls)
	}
	// Amount mismatch in provider response is rejected.
	badProvider, _ := NewStripeProvider(StripeConfig{APIKey: "sk_test", Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return jsonResponse(200, `{"id":"cs_bad","url":"https://checkout.stripe.com/c/pay/x","amount_total":1,"currency":"idr","status":"open","payment_status":"unpaid"}`), nil
	})})
	if _, err := badProvider.CreatePaymentLink(context.Background(), request); err == nil {
		t.Fatal("mismatched provider amount accepted")
	}
	if _, err := NewStripeProvider(StripeConfig{}); err == nil {
		t.Fatal("Stripe provider without API key accepted")
	}
	invalid := request
	invalid.SuccessURL = "http://example.com/ok"
	if err := invalid.Validate(); err == nil {
		t.Fatal("insecure payment return URL accepted")
	}
}

func jsonResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(body))}
}
