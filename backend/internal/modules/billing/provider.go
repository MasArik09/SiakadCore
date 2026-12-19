package billing

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

var ErrInvalidSignature = errors.New("invalid webhook HMAC-SHA256 signature")

type ProviderInvoiceInput struct {
	TenantID      uuid.UUID
	InvoiceID     uuid.UUID
	StudentID     uuid.UUID
	CustomerName  string
	CustomerEmail string
	Description   string
	Amount        int64
	ExpiresAt     time.Time
}

type ProviderInvoiceResult struct {
	ProviderPaymentID string
	VANumber          string
	CheckoutURL       string
	ExpiresAt         time.Time
}

// PaymentProvider decouples ledger logic from external payment gateways (PRD F-3.2).
type PaymentProvider interface {
	Name() string
	CreateInvoice(ctx context.Context, input ProviderInvoiceInput) (ProviderInvoiceResult, error)
	VerifyWebhook(rawBody []byte, signature string) error
	SignWebhook(rawBody []byte) string
}

// MockPaymentProvider is the local-first simulator adapter generating deterministic VA numbers
// and signing/verifying payloads with HMAC-SHA256.
type MockPaymentProvider struct {
	secret []byte
}

func NewMockPaymentProvider(webhookSecret string) *MockPaymentProvider {
	return &MockPaymentProvider{secret: []byte(webhookSecret)}
}

func (m *MockPaymentProvider) Name() string {
	return "mock"
}

func (m *MockPaymentProvider) CreateInvoice(_ context.Context, input ProviderInvoiceInput) (ProviderInvoiceResult, error) {
	expires := input.ExpiresAt
	if expires.IsZero() {
		expires = time.Now().UTC().Add(24 * time.Hour)
	}
	sum := sha256.Sum256([]byte(input.TenantID.String() + ":" + input.InvoiceID.String() + ":" + input.StudentID.String()))
	num := binary.BigEndian.Uint64(sum[:8]) % 1_000_000_000_000
	va := fmt.Sprintf("8808%012d", num)
	return ProviderInvoiceResult{
		VANumber:  va,
		ExpiresAt: expires,
	}, nil
}

func (m *MockPaymentProvider) SignWebhook(rawBody []byte) string {
	mac := hmac.New(sha256.New, m.secret)
	mac.Write(rawBody)
	return hex.EncodeToString(mac.Sum(nil))
}

func (m *MockPaymentProvider) VerifyWebhook(rawBody []byte, signature string) error {
	clean := strings.TrimSpace(signature)
	clean = strings.TrimPrefix(clean, "sha256=")
	if clean == "" {
		return ErrInvalidSignature
	}
	provided, err := hex.DecodeString(clean)
	if err != nil || len(provided) != sha256.Size {
		return ErrInvalidSignature
	}

	mac := hmac.New(sha256.New, m.secret)
	mac.Write(rawBody)
	expected := mac.Sum(nil)
	if !hmac.Equal(provided, expected) {
		return ErrInvalidSignature
	}
	return nil
}
