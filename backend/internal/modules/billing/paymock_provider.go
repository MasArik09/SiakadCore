package billing

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const payMockToleranceSeconds int64 = 300

var ErrSignatureExpired = errors.New("webhook signature timestamp outside 300s tolerance window")

// PayMockConfig configures the PayMock Studio external payment gateway adapter.
type PayMockConfig struct {
	BaseURL        string
	SecretKey      string
	WebhookSecret  string
	DefaultChannel string
	AppPublicURL   string
	HTTPClient     *http.Client
}

// PayMockProvider implements PaymentProvider against PayMock Studio (/api/v1/payments).
type PayMockProvider struct {
	baseURL        string
	secretKey      string
	webhookSecret  []byte
	defaultChannel string
	appPublicURL   string
	client         *http.Client
	nowFn          func() time.Time
}

func NewPayMockProvider(cfg PayMockConfig) *PayMockProvider {
	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if base == "" {
		base = "http://host.docker.internal:4050"
	}
	ch := strings.TrimSpace(cfg.DefaultChannel)
	if ch == "" {
		ch = "BCA_VA"
	}
	appURL := strings.TrimRight(strings.TrimSpace(cfg.AppPublicURL), "/")
	if appURL == "" {
		appURL = "http://localhost:3000"
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second}
	}
	return &PayMockProvider{
		baseURL:        base,
		secretKey:      strings.TrimSpace(cfg.SecretKey),
		webhookSecret:  []byte(strings.TrimSpace(cfg.WebhookSecret)),
		defaultChannel: ch,
		appPublicURL:   appURL,
		client:         client,
		nowFn:          time.Now,
	}
}

func (p *PayMockProvider) Name() string {
	return "paymock"
}

type payMockCreatePaymentRequest struct {
	ExternalID         string            `json:"external_id"`
	Amount             int64             `json:"amount"`
	Currency           string            `json:"currency"`
	Description        string            `json:"description"`
	Customer           payMockCustomer   `json:"customer"`
	Items              []payMockItem     `json:"items"`
	PaymentChannel     string            `json:"payment_channel,omitempty"`
	ExpiresInSeconds   int64             `json:"expires_in_seconds"`
	SuccessRedirectURL string            `json:"success_redirect_url"`
	FailureRedirectURL string            `json:"failure_redirect_url"`
	Metadata           map[string]string `json:"metadata"`
}

type payMockCustomer struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

type payMockItem struct {
	Name     string `json:"name"`
	Quantity int    `json:"quantity"`
	Price    int64  `json:"price"`
}

type payMockPaymentResponse struct {
	ID          string    `json:"id"`
	CheckoutURL string    `json:"checkout_url"`
	ExternalID  string    `json:"external_id"`
	Amount      int64     `json:"amount"`
	Status      string    `json:"status"`
	PaymentCode *string   `json:"payment_code"`
	ExpiresAt   time.Time `json:"expires_at"`
	Metadata    struct {
		TenantID  string `json:"tenant_id"`
		StudentID string `json:"student_id"`
		InvoiceID string `json:"invoice_id"`
	} `json:"metadata"`
	PaidAt *time.Time `json:"paid_at"`
}

// PayMockWebhookEnvelope matches the outgoing webhook payload sent by PayMock Studio.
type PayMockWebhookEnvelope struct {
	ID        string                 `json:"id"`
	Type      string                 `json:"type"`
	Created   int64                  `json:"created"`
	ProjectID string                 `json:"project_id"`
	Data      payMockPaymentResponse `json:"data"`
}

func (p *PayMockProvider) CreateInvoice(ctx context.Context, input ProviderInvoiceInput) (ProviderInvoiceResult, error) {
	if p.secretKey == "" {
		return ProviderInvoiceResult{}, errors.New("PAYMOCK_SECRET_KEY is not configured")
	}

	expiresInSec := int64(3600)
	if !input.ExpiresAt.IsZero() {
		diff := int64(time.Until(input.ExpiresAt).Seconds())
		if diff >= 30 && diff <= 604800 {
			expiresInSec = diff
		} else if diff > 604800 {
			expiresInSec = 604800
		}
	}

	desc := strings.TrimSpace(input.Description)
	if desc == "" {
		desc = "Pembayaran UKT SiakadCore"
	}
	custName := strings.TrimSpace(input.CustomerName)
	if custName == "" {
		custName = "Mahasiswa SiakadCore"
	}
	custEmail := strings.TrimSpace(input.CustomerEmail)
	if custEmail == "" {
		custEmail = "mahasiswa@siakadcore.local"
	}

	reqBody := payMockCreatePaymentRequest{
		ExternalID:         "INV-SIAKAD-" + input.InvoiceID.String(),
		Amount:             input.Amount,
		Currency:           "IDR",
		Description:        desc,
		Customer:           payMockCustomer{Name: custName, Email: custEmail},
		Items:              []payMockItem{{Name: desc, Quantity: 1, Price: input.Amount}},
		PaymentChannel:     p.defaultChannel,
		ExpiresInSeconds:   expiresInSec,
		SuccessRedirectURL: p.appPublicURL + "/billing?payment=success",
		FailureRedirectURL: p.appPublicURL + "/billing?payment=failed",
		Metadata: map[string]string{
			"tenant_id":  input.TenantID.String(),
			"student_id": input.StudentID.String(),
			"invoice_id": input.InvoiceID.String(),
		},
	}

	raw, err := json.Marshal(reqBody)
	if err != nil {
		return ProviderInvoiceResult{}, fmt.Errorf("marshal paymock request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/api/v1/payments", bytes.NewReader(raw))
	if err != nil {
		return ProviderInvoiceResult{}, fmt.Errorf("build paymock request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.secretKey)
	httpReq.Header.Set("Idempotency-Key", "siakad-inv-"+input.InvoiceID.String())

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return ProviderInvoiceResult{}, fmt.Errorf("call paymock create payment: %w", err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return ProviderInvoiceResult{}, fmt.Errorf("read paymock response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ProviderInvoiceResult{}, fmt.Errorf("paymock rejected payment (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}

	var parsed payMockPaymentResponse
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return ProviderInvoiceResult{}, fmt.Errorf("parse paymock response: %w", err)
	}

	va := ""
	if parsed.PaymentCode != nil {
		va = *parsed.PaymentCode
	}
	expiresAt := parsed.ExpiresAt
	if expiresAt.IsZero() {
		expiresAt = p.nowFn().UTC().Add(time.Duration(expiresInSec) * time.Second)
	}

	return ProviderInvoiceResult{
		ProviderPaymentID: parsed.ID,
		VANumber:          va,
		CheckoutURL:       parsed.CheckoutURL,
		ExpiresAt:         expiresAt,
	}, nil
}

// SimulatePayment calls PayMock Studio's simulation API (action: succeed | fail | expire).
func (p *PayMockProvider) SimulatePayment(ctx context.Context, paymentID, action, channel string) error {
	if strings.TrimSpace(paymentID) == "" {
		return errors.New("invoice has no PayMock payment ID")
	}
	body := map[string]string{"action": action}
	if action == "succeed" {
		if strings.TrimSpace(channel) == "" {
			channel = p.defaultChannel
		}
		body["channel"] = channel
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/api/v1/payments/"+paymentID+"/simulate", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.secretKey)

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return fmt.Errorf("call paymock simulate: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		respBytes, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("paymock simulate failed (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}
	return nil
}

// SignWebhook produces PayMock's X-PayMock-Signature header: "t=<unix_seconds>,v1=<hmac_sha256_hex>".
func (p *PayMockProvider) SignWebhook(rawBody []byte) string {
	ts := strconv.FormatInt(p.nowFn().Unix(), 10)
	return p.signAt(ts, rawBody)
}

func (p *PayMockProvider) signAt(ts string, rawBody []byte) string {
	mac := hmac.New(sha256.New, p.webhookSecret)
	mac.Write([]byte(ts))
	mac.Write([]byte("."))
	mac.Write(rawBody)
	return fmt.Sprintf("t=%s,v1=%s", ts, hex.EncodeToString(mac.Sum(nil)))
}

// VerifyWebhook validates PayMock's X-PayMock-Signature header ("t=<unix>,v1=<hex>")
// using constant-time HMAC-SHA256("<t>.<rawBody>") and a 300-second timestamp tolerance window.
func (p *PayMockProvider) VerifyWebhook(rawBody []byte, signature string) error {
	if len(p.webhookSecret) == 0 {
		return ErrInvalidSignature
	}
	ts, sigHex, ok := parsePayMockSignatureHeader(signature)
	if !ok {
		return ErrInvalidSignature
	}

	tsInt, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return ErrInvalidSignature
	}
	delta := math.Abs(float64(p.nowFn().Unix() - tsInt))
	if delta > float64(payMockToleranceSeconds) {
		return ErrSignatureExpired
	}

	provided, err := hex.DecodeString(sigHex)
	if err != nil || len(provided) != sha256.Size {
		return ErrInvalidSignature
	}

	mac := hmac.New(sha256.New, p.webhookSecret)
	mac.Write([]byte(ts))
	mac.Write([]byte("."))
	mac.Write(rawBody)
	expected := mac.Sum(nil)

	if !hmac.Equal(provided, expected) {
		return ErrInvalidSignature
	}
	return nil
}

func parsePayMockSignatureHeader(header string) (ts, v1 string, ok bool) {
	parts := strings.Split(strings.TrimSpace(header), ",")
	for _, part := range parts {
		kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
		if len(kv) != 2 {
			continue
		}
		switch strings.TrimSpace(kv[0]) {
		case "t":
			ts = strings.TrimSpace(kv[1])
		case "v1":
			v1 = strings.TrimSpace(kv[1])
		}
	}
	return ts, v1, ts != "" && v1 != ""
}
