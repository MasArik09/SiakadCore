package billing

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestMockPaymentProviderCreateAndVerify(t *testing.T) {
	p := NewMockPaymentProvider("test-webhook-secret-32-bytes-long")
	res, err := p.CreateInvoice(context.Background(), ProviderInvoiceInput{
		TenantID:  uuid.New(),
		InvoiceID: uuid.New(),
		StudentID: uuid.New(),
		Amount:    4500000,
		ExpiresAt: time.Now().UTC().Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatalf("CreateInvoice: %v", err)
	}
	if !strings.HasPrefix(res.VANumber, "8808") || len(res.VANumber) != 16 {
		t.Fatalf("unexpected VA format: %q", res.VANumber)
	}

	raw := []byte(`{"tenant_id":"00f061c0-e039-46c5-a17e-4f20e423f354","invoice_id":"11111111-1111-4111-8111-111111111111","provider_tx_id":"TX-001","amount":4500000}`)
	sig := p.SignWebhook(raw)

	if err := p.VerifyWebhook(raw, sig); err != nil {
		t.Fatalf("expected valid signature to pass, got %v", err)
	}
	if err := p.VerifyWebhook(raw, "sha256="+sig); err != nil {
		t.Fatalf("expected sha256= prefixed signature to pass, got %v", err)
	}

	// Tampered body must fail.
	tampered := []byte(`{"tenant_id":"00f061c0-e039-46c5-a17e-4f20e423f354","invoice_id":"11111111-1111-4111-8111-111111111111","provider_tx_id":"TX-001","amount":100}`)
	if err := p.VerifyWebhook(tampered, sig); err == nil {
		t.Fatal("expected tampered body to fail verification")
	}

	// Wrong signature must fail.
	if err := p.VerifyWebhook(raw, strings.Repeat("a", 64)); err == nil {
		t.Fatal("expected wrong signature to fail verification")
	}

	// Empty signature must fail.
	if err := p.VerifyWebhook(raw, ""); err == nil {
		t.Fatal("expected empty signature to fail verification")
	}
}
