package billing

import (
	"time"

	"github.com/google/uuid"
)

const (
	InvoiceStatusUnpaid            = "UNPAID"
	InvoiceStatusPaid              = "PAID"
	InvoiceStatusExpired           = "EXPIRED"
	InvoiceStatusLatePaymentReview = "LATE_PAYMENT_REVIEW"
	InvoiceStatusCancelled         = "CANCELLED"

	LedgerTypeDebit    = "DEBIT"
	LedgerTypeCredit   = "CREDIT"
	LedgerTypeReversal = "REVERSAL"

	SimActionPaySuccess      = "PAY_SUCCESS"
	SimActionDuplicate5x     = "DUPLICATE_WEBHOOK_5X"
	SimActionPayAfterExpired = "PAY_AFTER_EXPIRED"
	SimActionInvalidSig      = "INVALID_SIGNATURE"
	SimActionResetUnpaid     = "RESET_UNPAID"
)

type Invoice struct {
	ID               uuid.UUID `json:"id"`
	TenantID         uuid.UUID `json:"tenant_id"`
	StudentID        uuid.UUID `json:"student_id"`
	StudentName      string    `json:"student_name,omitempty"`
	StudentEmail     string    `json:"student_email,omitempty"`
	StudentNIM       *string   `json:"student_nim,omitempty"`
	TermID           uuid.UUID `json:"term_id"`
	TermCode         string    `json:"term_code,omitempty"`
	TermName         string    `json:"term_name,omitempty"`
	TotalAmount      int64     `json:"total_amount"`
	Status            string    `json:"status"`
	ProviderVANumber  string    `json:"provider_va_number"`
	ProviderPaymentID *string   `json:"provider_payment_id,omitempty"`
	CheckoutURL       *string   `json:"checkout_url,omitempty"`
	ExpiresAt         time.Time `json:"expires_at"`
	Version          int       `json:"version"`
	CreatedAt        time.Time `json:"created_at"`
	// Computed strictly from append-only ledger_entries aggregation (PRD F-3.1).
	TotalDebit    int64 `json:"total_debit"`
	TotalCredit   int64 `json:"total_credit"`
	TotalReversal int64 `json:"total_reversal"`
	BalanceDue    int64 `json:"balance_due"`
}

type LedgerEntry struct {
	ID           uuid.UUID `json:"id"`
	TenantID     uuid.UUID `json:"tenant_id"`
	InvoiceID    uuid.UUID `json:"invoice_id"`
	StudentID    uuid.UUID `json:"student_id"`
	EntryType    string    `json:"entry_type"`
	Amount       int64     `json:"amount"`
	ProviderTxID *string   `json:"provider_tx_id,omitempty"`
	Description  string    `json:"description"`
	CreatedAt    time.Time `json:"created_at"`
}

type CreateInvoiceRequest struct {
	StudentID   uuid.UUID `json:"student_id"`
	TermID      uuid.UUID `json:"term_id"`
	TotalAmount int64     `json:"total_amount"`
	ExpiresInH  int       `json:"expires_in_hours"`
	Description string    `json:"description"`
}

// PaymentWebhookPayload is the signed canonical JSON body sent by the PaymentProvider.
// TenantID is included inside the HMAC-SHA256 signed payload so the webhook handler
// can safely open WithTenantTx without a JWT (DESIGN.md §3).
type PaymentWebhookPayload struct {
	TenantID     uuid.UUID `json:"tenant_id"`
	InvoiceID    uuid.UUID `json:"invoice_id"`
	ProviderTxID string    `json:"provider_tx_id"`
	Amount       int64     `json:"amount"`
	PaidAt       time.Time `json:"paid_at"`
}

type WebhookResult struct {
	InvoiceID     uuid.UUID `json:"invoice_id"`
	ProviderTxID  string    `json:"provider_tx_id"`
	InvoiceStatus string    `json:"invoice_status"`
	Idempotent    bool      `json:"idempotent"`
	Message       string    `json:"message"`
}

type SimulatorActionRequest struct {
	Action    string    `json:"action"`
	InvoiceID uuid.UUID `json:"invoice_id"`
	Amount    int64     `json:"amount,omitempty"`
}

type SimulatorAttempt struct {
	Attempt    int    `json:"attempt"`
	HTTPStatus int    `json:"http_status"`
	Idempotent bool   `json:"idempotent"`
	Status     string `json:"invoice_status,omitempty"`
	Detail     string `json:"detail"`
}

type SimulatorActionResult struct {
	Action        string             `json:"action"`
	Summary       string             `json:"summary"`
	ProviderTxID  string             `json:"provider_tx_id,omitempty"`
	CreditCount   int                `json:"credit_entries_count"`
	Invoice       *Invoice           `json:"invoice,omitempty"`
	Attempts      []SimulatorAttempt `json:"attempts,omitempty"`
	SignatureUsed string             `json:"signature_preview,omitempty"`
}
