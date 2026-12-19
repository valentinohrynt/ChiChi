// Package payments implements provider-neutral payment link, status/refund
// and verified webhook handling. Browser redirects are never proof of payment.
package payments

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

var (
	idempotencyPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)
	referencePattern   = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)
	currencyPattern    = regexp.MustCompile(`^[A-Za-z]{3}$`)
)

type PaymentRequest struct {
	Workspace      string `json:"workspace"`
	Reference      string `json:"reference"`
	AmountMinor    int64  `json:"amount_minor"`
	Currency       string `json:"currency"`
	Description    string `json:"description"`
	SuccessURL     string `json:"success_url"`
	CancelURL      string `json:"cancel_url"`
	IdempotencyKey string `json:"idempotency_key"`
}

func (r PaymentRequest) Validate() error {
	if strings.TrimSpace(r.Workspace) == "" || !referencePattern.MatchString(r.Reference) || r.AmountMinor <= 0 || r.AmountMinor > 1_000_000_000_000 ||
		!currencyPattern.MatchString(r.Currency) || strings.TrimSpace(r.Description) == "" || len(r.Description) > 500 || !idempotencyPattern.MatchString(r.IdempotencyKey) {
		return errors.New("invalid payment request")
	}
	for _, raw := range []string{r.SuccessURL, r.CancelURL} {
		if err := validateReturnURL(raw); err != nil {
			return err
		}
	}
	return nil
}

func validateReturnURL(raw string) error {
	if len(raw) > 2048 {
		return errors.New("invalid payment return URL")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return errors.New("invalid payment return URL")
	}
	host := strings.ToLower(u.Hostname())
	if u.Scheme != "https" && !(u.Scheme == "http" && (host == "localhost" || host == "127.0.0.1")) {
		return errors.New("payment return URL must use HTTPS")
	}
	return nil
}

type PaymentLink struct {
	ID             string    `json:"id"`
	Workspace      string    `json:"workspace"`
	Provider       string    `json:"provider"`
	ProviderRef    string    `json:"provider_ref"`
	URL            string    `json:"url"`
	Reference      string    `json:"reference"`
	AmountMinor    int64     `json:"amount_minor"`
	Currency       string    `json:"currency"`
	Status         string    `json:"status"`
	PaymentStatus  string    `json:"payment_status,omitempty"`
	IdempotencyKey string    `json:"idempotency_key"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type PaymentState struct {
	ProviderRef     string `json:"provider_ref"`
	Status          string `json:"status"`
	PaymentStatus   string `json:"payment_status"`
	AmountMinor     int64  `json:"amount_minor"`
	Currency        string `json:"currency"`
	Paid            bool   `json:"paid"`
	PaymentIntentID string `json:"payment_intent_id,omitempty"`
}

type RefundRequest struct {
	Workspace      string `json:"workspace"`
	PaymentRef     string `json:"payment_ref"`
	AmountMinor    int64  `json:"amount_minor,omitempty"`
	Reason         string `json:"reason,omitempty"`
	IdempotencyKey string `json:"idempotency_key"`
}

type Refund struct {
	ID             string    `json:"id"`
	Provider       string    `json:"provider"`
	ProviderRef    string    `json:"provider_ref"`
	PaymentRef     string    `json:"payment_ref"`
	AmountMinor    int64     `json:"amount_minor"`
	Currency       string    `json:"currency"`
	Status         string    `json:"status"`
	IdempotencyKey string    `json:"idempotency_key"`
	CreatedAt      time.Time `json:"created_at"`
}

type Provider interface {
	ID() string
	CreatePaymentLink(ctx context.Context, request PaymentRequest) (PaymentLink, error)
	GetPaymentState(ctx context.Context, providerRef string) (PaymentState, error)
	Refund(ctx context.Context, request RefundRequest, payment PaymentLink) (Refund, error)
}

type StripeConfig struct {
	APIKey    string
	BaseURL   string
	Timeout   time.Duration
	Transport http.RoundTripper
}

type StripeProvider struct {
	cfg StripeConfig
}

func NewStripeProvider(cfg StripeConfig) (*StripeProvider, error) {
	if strings.TrimSpace(cfg.APIKey) == "" || len(cfg.APIKey) > 512 {
		return nil, errors.New("Stripe API key required")
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://api.stripe.com/v1"
	}
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	if !strings.HasPrefix(cfg.BaseURL, "https://") && !strings.HasPrefix(cfg.BaseURL, "http://127.0.0.1") && !strings.HasPrefix(cfg.BaseURL, "http://localhost") {
		return nil, errors.New("Stripe endpoint must use HTTPS or localhost")
	}
	if cfg.Timeout <= 0 || cfg.Timeout > 30*time.Second {
		cfg.Timeout = 15 * time.Second
	}
	return &StripeProvider{cfg: cfg}, nil
}

func (s *StripeProvider) ID() string { return "stripe" }

func (s *StripeProvider) do(ctx context.Context, method, endpoint string, form url.Values, idempotencyKey string, out any) error {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	callCtx, cancel := context.WithTimeout(ctx, s.cfg.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(callCtx, method, s.cfg.BaseURL+endpoint, body)
	if err != nil {
		return errors.New("invalid Stripe request")
	}
	req.Header.Set("Authorization", "Bearer "+s.cfg.APIKey)
	req.Header.Set("Accept", "application/json")
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	client := &http.Client{Timeout: s.cfg.Timeout, Transport: s.cfg.Transport, CheckRedirect: func(*http.Request, []*http.Request) error {
		return errors.New("payment provider redirects denied")
	}}
	res, err := client.Do(req)
	if err != nil {
		return errors.New("payment provider unavailable")
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 2*1024*1024+1))
	if err != nil || len(raw) > 2*1024*1024 {
		return errors.New("invalid payment provider response")
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		var apiErr struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(raw, &apiErr) == nil && apiErr.Error.Message != "" && len(apiErr.Error.Message) < 300 {
			return fmt.Errorf("payment provider rejected request: %s", apiErr.Error.Message)
		}
		return fmt.Errorf("payment provider HTTP %d", res.StatusCode)
	}
	if json.Unmarshal(raw, out) != nil {
		return errors.New("invalid payment provider JSON")
	}
	return nil
}

type stripeSession struct {
	ID                string `json:"id"`
	URL               string `json:"url"`
	AmountTotal       int64  `json:"amount_total"`
	Currency          string `json:"currency"`
	Status            string `json:"status"`
	PaymentStatus     string `json:"payment_status"`
	PaymentIntent     string `json:"payment_intent"`
	ClientReferenceID string `json:"client_reference_id"`
}

func validStripeSession(session stripeSession, expectedAmount int64, expectedCurrency string) error {
	if session.ID == "" || len(session.ID) > 191 || session.AmountTotal != expectedAmount || !strings.EqualFold(session.Currency, expectedCurrency) {
		return errors.New("payment provider returned mismatched amount, currency or reference")
	}
	if session.URL != "" {
		u, err := url.Parse(session.URL)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
			return errors.New("payment provider returned invalid checkout URL")
		}
	}
	return nil
}

func (s *StripeProvider) CreatePaymentLink(ctx context.Context, request PaymentRequest) (PaymentLink, error) {
	var link PaymentLink
	if err := request.Validate(); err != nil {
		return link, err
	}
	form := url.Values{}
	form.Set("mode", "payment")
	form.Set("success_url", request.SuccessURL)
	form.Set("cancel_url", request.CancelURL)
	form.Set("client_reference_id", request.Reference)
	form.Set("line_items[0][quantity]", "1")
	form.Set("line_items[0][price_data][currency]", strings.ToLower(request.Currency))
	form.Set("line_items[0][price_data][unit_amount]", strconv.FormatInt(request.AmountMinor, 10))
	form.Set("line_items[0][price_data][product_data][name]", request.Description)
	form.Set("metadata[reference]", request.Reference)
	var session stripeSession
	if err := s.do(ctx, http.MethodPost, "/checkout/sessions", form, request.IdempotencyKey, &session); err != nil {
		return link, err
	}
	if err := validStripeSession(session, request.AmountMinor, request.Currency); err != nil {
		return link, err
	}
	if session.URL == "" {
		return link, errors.New("payment provider did not return a checkout URL")
	}
	now := time.Now().UTC()
	return PaymentLink{
		Workspace: request.Workspace, Provider: s.ID(), ProviderRef: session.ID, URL: session.URL,
		Reference: request.Reference, AmountMinor: request.AmountMinor, Currency: strings.ToUpper(request.Currency),
		Status: "created", PaymentStatus: session.PaymentStatus, IdempotencyKey: request.IdempotencyKey,
		CreatedAt: now, UpdatedAt: now,
	}, nil
}

func (s *StripeProvider) GetPaymentState(ctx context.Context, providerRef string) (PaymentState, error) {
	var state PaymentState
	if providerRef == "" || len(providerRef) > 191 || strings.ContainsAny(providerRef, "/?#") {
		return state, errors.New("invalid payment reference")
	}
	var session stripeSession
	if err := s.do(ctx, http.MethodGet, "/checkout/sessions/"+url.PathEscape(providerRef), nil, "", &session); err != nil {
		return state, err
	}
	if session.ID == "" || session.AmountTotal <= 0 || !currencyPattern.MatchString(session.Currency) {
		return state, errors.New("invalid payment provider state")
	}
	return PaymentState{
		ProviderRef: session.ID, Status: session.Status, PaymentStatus: session.PaymentStatus,
		AmountMinor: session.AmountTotal, Currency: strings.ToUpper(session.Currency),
		Paid: session.Status == "complete" && session.PaymentStatus == "paid", PaymentIntentID: session.PaymentIntent,
	}, nil
}

func (s *StripeProvider) Refund(ctx context.Context, request RefundRequest, payment PaymentLink) (Refund, error) {
	var refund Refund
	if !idempotencyPattern.MatchString(request.IdempotencyKey) || strings.TrimSpace(request.PaymentRef) == "" || len(request.Reason) > 200 {
		return refund, errors.New("invalid refund request")
	}
	if request.AmountMinor < 0 || request.AmountMinor > payment.AmountMinor || payment.AmountMinor <= 0 {
		return refund, errors.New("invalid refund amount")
	}
	state, err := s.GetPaymentState(ctx, payment.ProviderRef)
	if err != nil {
		return refund, err
	}
	if !state.Paid || state.PaymentIntentID == "" {
		return refund, errors.New("payment is not verified as paid")
	}
	form := url.Values{}
	form.Set("payment_intent", state.PaymentIntentID)
	if request.AmountMinor > 0 {
		form.Set("amount", strconv.FormatInt(request.AmountMinor, 10))
	}
	if request.Reason != "" {
		form.Set("metadata[reason]", request.Reason)
	}
	form.Set("metadata[reference]", request.PaymentRef)
	var parsed struct {
		ID       string `json:"id"`
		Status   string `json:"status"`
		Amount   int64  `json:"amount"`
		Currency string `json:"currency"`
	}
	if err := s.do(ctx, http.MethodPost, "/refunds", form, request.IdempotencyKey, &parsed); err != nil {
		return refund, err
	}
	if parsed.ID == "" || parsed.Amount <= 0 || parsed.Amount > payment.AmountMinor || !strings.EqualFold(parsed.Currency, payment.Currency) {
		return refund, errors.New("refund provider response mismatch")
	}
	return Refund{Provider: s.ID(), ProviderRef: parsed.ID, PaymentRef: request.PaymentRef, AmountMinor: parsed.Amount, Currency: strings.ToUpper(parsed.Currency), Status: parsed.Status, IdempotencyKey: request.IdempotencyKey, CreatedAt: time.Now().UTC()}, nil
}

// VerifyStripeSignature checks t= and one or more v1= signatures against the
// raw request body and enforces a replay timestamp tolerance.
func VerifyStripeSignature(secret, header string, body []byte, now time.Time, tolerance time.Duration) error {
	if len(secret) < 16 || header == "" || len(header) > 4096 {
		return errors.New("invalid Stripe signature")
	}
	if tolerance <= 0 {
		tolerance = 5 * time.Minute
	}
	timestamp := int64(0)
	signatures := []string{}
	for _, part := range strings.Split(header, ",") {
		key, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		switch key {
		case "t":
			if timestamp != 0 {
				return errors.New("invalid Stripe signature timestamp")
			}
			parsed, err := strconv.ParseInt(value, 10, 64)
			if err != nil || parsed <= 0 {
				return errors.New("invalid Stripe signature timestamp")
			}
			timestamp = parsed
		case "v1":
			if len(value) != 64 {
				return errors.New("invalid Stripe signature")
			}
			if _, err := hex.DecodeString(value); err != nil {
				return errors.New("invalid Stripe signature")
			}
			signatures = append(signatures, value)
		}
	}
	if timestamp == 0 || len(signatures) == 0 || len(signatures) > 5 {
		return errors.New("invalid Stripe signature")
	}
	delta := now.Unix() - timestamp
	if delta < 0 {
		delta = -delta
	}
	if delta > int64(tolerance/time.Second) {
		return errors.New("Stripe signature timestamp outside tolerance")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(timestamp, 10)))
	mac.Write([]byte("."))
	mac.Write(body)
	expected := mac.Sum(nil)
	for _, signature := range signatures {
		decoded, _ := hex.DecodeString(signature)
		if hmac.Equal(decoded, expected) {
			return nil
		}
	}
	return errors.New("invalid Stripe signature")
}

type StripeEvent struct {
	ID                string `json:"id"`
	Type              string `json:"type"`
	CheckoutSessionID string `json:"checkout_session_id,omitempty"`
	PaymentIntentID   string `json:"payment_intent_id,omitempty"`
	AmountMinor       int64  `json:"amount_minor,omitempty"`
	Currency          string `json:"currency,omitempty"`
	PaymentStatus     string `json:"payment_status,omitempty"`
	Status            string `json:"status,omitempty"`
	Reference         string `json:"reference,omitempty"`
	Paid              bool   `json:"paid,omitempty"`
}

func ParseStripeEvent(raw []byte) (StripeEvent, error) {
	var event StripeEvent
	if len(raw) == 0 || len(raw) > 2*1024*1024 {
		return event, errors.New("invalid Stripe event size")
	}
	var envelope struct {
		ID   string `json:"id"`
		Type string `json:"type"`
		Data struct {
			Object stripeSession `json:"object"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil || envelope.ID == "" || len(envelope.ID) > 191 || envelope.Type == "" || len(envelope.Type) > 100 {
		return event, errors.New("invalid Stripe event")
	}
	obj := envelope.Data.Object
	event = StripeEvent{
		ID: envelope.ID, Type: envelope.Type, CheckoutSessionID: obj.ID, PaymentIntentID: obj.PaymentIntent,
		AmountMinor: obj.AmountTotal, Currency: strings.ToUpper(obj.Currency), PaymentStatus: obj.PaymentStatus,
		Status: obj.Status, Reference: obj.ClientReferenceID,
	}
	switch envelope.Type {
	case "checkout.session.completed", "checkout.session.async_payment_succeeded":
		event.Paid = obj.PaymentStatus == "paid" && obj.Status == "complete" && obj.AmountTotal > 0
	case "checkout.session.async_payment_failed", "checkout.session.expired":
		event.Paid = false
	}
	return event, nil
}

type Registry struct {
	mu        sync.RWMutex
	providers map[string]Provider
}

func NewRegistry() *Registry { return &Registry{providers: map[string]Provider{}} }
func (r *Registry) Register(provider Provider) error {
	if provider == nil || strings.TrimSpace(provider.ID()) == "" {
		return errors.New("invalid payment provider")
	}
	r.mu.Lock()
	r.providers[provider.ID()] = provider
	r.mu.Unlock()
	return nil
}
func (r *Registry) Get(id string) (Provider, error) {
	r.mu.RLock()
	p, ok := r.providers[id]
	r.mu.RUnlock()
	if !ok {
		return nil, errors.New("payment provider not configured")
	}
	return p, nil
}
