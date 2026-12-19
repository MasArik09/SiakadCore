package billing

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestPayMockProviderCreateAndSignatureVerification(t *testing.T) {
	var gotAuth, gotIdemp string
	var gotReq map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/payments" || r.Method != http.MethodPost {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		gotAuth = r.Header.Get("Authorization")
		gotIdemp = r.Header.Get("Idempotency-Key")
		if err := json.NewDecoder(r.Body).Decode(&gotReq); err != nil {
			t.Errorf("decode request: %v", err)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{
			"id": "pay_test_123",
			"checkout_url": "http://localhost:4050/checkout/chk_abc",
			"payment_code": "8808123456789012",
			"status": "PENDING",
			"expires_at": "2026-12-20T12:00:00Z"
		}`))
	}))
	defer srv.Close()

	provider := NewPayMockProvider(PayMockConfig{
		BaseURL:        srv.URL,
		SecretKey:      "sk_test_demo_paymock_001",
		WebhookSecret:  "whsec_demo_paymock_001",
		DefaultChannel: "BCA_VA",
		AppPublicURL:   "http://localhost:3000",
	})

	fixedNow := time.Unix(1766144700, 0).UTC()
	provider.nowFn = func() time.Time { return fixedNow }

	tenantID := uuid.New()
	invoiceID := uuid.New()
	studentID := uuid.New()

	res, err := provider.CreateInvoice(context.Background(), ProviderInvoiceInput{
		TenantID:      tenantID,
		InvoiceID:     invoiceID,
		StudentID:     studentID,
		CustomerName:  "Alya Putri",
		CustomerEmail: "mahasiswa@kampus-a.ac.id",
		Description:   "UKT Semester Ganjil",
		Amount:        4500000,
		ExpiresAt:     fixedNow.Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateInvoice: %v", err)
	}
	if gotAuth != "Bearer sk_test_demo_paymock_001" {
		t.Fatalf("unexpected Authorization header: %q", gotAuth)
	}
	if gotIdemp != "siakad-inv-"+invoiceID.String() {
		t.Fatalf("unexpected Idempotency-Key: %q", gotIdemp)
	}
	meta, _ := gotReq["metadata"].(map[string]any)
	if meta["tenant_id"] != tenantID.String() || meta["invoice_id"] != invoiceID.String() {
		t.Fatalf("metadata missing tenant/invoice IDs: %+v", meta)
	}
	if res.ProviderPaymentID != "pay_test_123" || res.VANumber != "8808123456789012" || res.CheckoutURL == "" {
		t.Fatalf("unexpected response: %+v", res)
	}

	raw := []byte(`{"id":"evt_1","type":"payment.succeeded","data":{"id":"pay_test_123"}}`)
	validHeader := provider.SignWebhook(raw)

	if err := provider.VerifyWebhook(raw, validHeader); err != nil {
		t.Fatalf("expected valid PayMock signature to pass, got %v", err)
	}

	// Tampered body must fail.
	if err := provider.VerifyWebhook([]byte(`{"id":"evt_1","type":"payment.succeeded","data":{"id":"pay_hacked"}}`), validHeader); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("expected ErrInvalidSignature on tampered body, got %v", err)
	}

	// Timestamp older than 300s must fail with ErrSignatureExpired.
	staleTS := strconv.FormatInt(fixedNow.Add(-301*time.Second).Unix(), 10)
	staleHeader := provider.signAt(staleTS, raw)
	if err := provider.VerifyWebhook(raw, staleHeader); !errors.Is(err, ErrSignatureExpired) {
		t.Fatalf("expected ErrSignatureExpired on stale timestamp, got %v", err)
	}

	// Wrong format / missing header must fail.
	if err := provider.VerifyWebhook(raw, "sha256=abc"); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("expected ErrInvalidSignature on wrong header format, got %v", err)
	}
}
