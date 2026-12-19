package billing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/siakadcore/backend/internal/platform/db"
)

const (
	maxCASAttempts        = 3
	defaultTuitionAmount  = int64(4500000)
	defaultExpiryHours    = 72
)

var (
	ErrInvoiceNotFound    = errors.New("invoice not found")
	ErrInvoiceConflict    = errors.New("an active invoice already exists for this student and academic term")
	ErrInvoiceAlreadyPaid = errors.New("invoice has already been settled")
	ErrInvoiceCancelled   = errors.New("invoice has been cancelled")
	ErrInvalidPayload     = errors.New("invalid webhook or invoice payload")
	ErrInsufficientAmount = errors.New("payment amount is lower than invoice total")
	ErrActiveTermNotFound = errors.New("no active academic term found for this tenant")
	ErrForbiddenInvoice   = errors.New("forbidden: you do not have access to this invoice")
	ErrDemoModeDisabled   = errors.New("payment simulator is disabled outside demo mode")
	ErrUnknownAction      = errors.New("unsupported simulator action")

	errVersionConflict = errors.New("optimistic lock version conflict")
	errIdempotentHit   = errors.New("idempotent webhook hit")
)

type Service struct {
	pool           *pgxpool.Pool
	provider       PaymentProvider
	mock           *MockPaymentProvider
	payMock        *PayMockProvider
	enableDemoMode bool
}

func NewService(pool *pgxpool.Pool, provider PaymentProvider, mock *MockPaymentProvider, payMock *PayMockProvider, enableDemoMode bool) *Service {
	return &Service{
		pool:           pool,
		provider:       provider,
		mock:           mock,
		payMock:        payMock,
		enableDemoMode: enableDemoMode,
	}
}

func (s *Service) ActiveProviderName() string {
	return s.provider.Name()
}

// CreateInvoice creates a new tuition invoice and writes its initial DEBIT row into ledger_entries.
func (s *Service) CreateInvoice(ctx context.Context, tenantID uuid.UUID, req CreateInvoiceRequest) (Invoice, error) {
	if req.StudentID == uuid.Nil || req.TotalAmount <= 0 {
		return Invoice{}, ErrInvalidPayload
	}
	expiresHours := req.ExpiresInH
	if expiresHours <= 0 {
		expiresHours = defaultExpiryHours
	}
	desc := strings.TrimSpace(req.Description)
	if desc == "" {
		desc = "Penerbitan tagihan UKT semester aktif"
	}

	var createdID uuid.UUID
	err := db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		termID := req.TermID
		if termID == uuid.Nil {
			if err := tx.QueryRow(ctx, `SELECT id FROM academic_terms WHERE is_active = TRUE LIMIT 1`).Scan(&termID); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrActiveTermNotFound
				}
				return err
			}
		}

		// Ensure student exists within this tenant and load customer info for external payment gateways.
		var studentName, studentEmail string
		if err := tx.QueryRow(ctx, `
			SELECT COALESCE(full_name, email), email
			FROM users
			WHERE id = $1 AND role = 'mahasiswa'
		`, req.StudentID).Scan(&studentName, &studentEmail); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrInvoiceNotFound
			}
			return err
		}

		invoiceID := uuid.New()
		provRes, err := s.provider.CreateInvoice(ctx, ProviderInvoiceInput{
			TenantID:      tenantID,
			InvoiceID:     invoiceID,
			StudentID:     req.StudentID,
			CustomerName:  studentName,
			CustomerEmail: studentEmail,
			Description:   desc,
			Amount:        req.TotalAmount,
			ExpiresAt:     time.Now().UTC().Add(time.Duration(expiresHours) * time.Hour),
		})
		if err != nil {
			return fmt.Errorf("payment provider create invoice: %w", err)
		}

		var provPayID, checkoutURL *string
		if provRes.ProviderPaymentID != "" {
			v := provRes.ProviderPaymentID
			provPayID = &v
		}
		if provRes.CheckoutURL != "" {
			v := provRes.CheckoutURL
			checkoutURL = &v
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO invoices (id, tenant_id, student_id, term_id, total_amount, status, provider_va_number, provider_payment_id, checkout_url, expires_at, version)
			VALUES ($1, $2, $3, $4, $5, 'UNPAID', $6, $7, $8, $9, 1)
		`, invoiceID, tenantID, req.StudentID, termID, req.TotalAmount, provRes.VANumber, provPayID, checkoutURL, provRes.ExpiresAt); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return ErrInvoiceConflict
			}
			return err
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO ledger_entries (tenant_id, invoice_id, student_id, entry_type, amount, description)
			VALUES ($1, $2, $3, 'DEBIT', $4, $5)
		`, tenantID, invoiceID, req.StudentID, req.TotalAmount, desc); err != nil {
			return err
		}

		createdID = invoiceID
		return nil
	})
	if err != nil {
		return Invoice{}, err
	}

	return s.GetInvoiceByID(ctx, tenantID, createdID)
}

// ProcessPaymentWebhook verifies HMAC-SHA256 before touching PostgreSQL, then runs an
// Optimistic CAS Retry Loop (DESIGN.md §4.C) to guarantee idempotency and handle Expiry vs Payment races.
func (s *Service) ProcessPaymentWebhook(ctx context.Context, rawBody []byte, signature string) (WebhookResult, error) {
	verifier := PaymentProvider(s.mock)
	if s.mock == nil {
		verifier = s.provider
	}
	if err := verifier.VerifyWebhook(rawBody, signature); err != nil {
		return WebhookResult{}, ErrInvalidSignature
	}

	var payload PaymentWebhookPayload
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		return WebhookResult{}, ErrInvalidPayload
	}
	payload.ProviderTxID = strings.TrimSpace(payload.ProviderTxID)
	if payload.TenantID == uuid.Nil || payload.InvoiceID == uuid.Nil || payload.ProviderTxID == "" || payload.Amount <= 0 {
		return WebhookResult{}, ErrInvalidPayload
	}

	return s.recordVerifiedPayment(ctx, payload, "HMAC-SHA256")
}

// ProcessPayMockWebhook verifies PayMock Studio's X-PayMock-Signature header (t=<unix>,v1=<hex>, ±300s),
// resolves tenant_id from signed data.metadata.tenant_id, and deduplicates resends using (data.id, type).
func (s *Service) ProcessPayMockWebhook(ctx context.Context, rawBody []byte, signature, eventHeader string) (WebhookResult, error) {
	verifier := s.payMock
	if verifier == nil {
		return WebhookResult{}, errors.New("paymock webhook receiver is not configured")
	}
	if err := verifier.VerifyWebhook(rawBody, signature); err != nil {
		return WebhookResult{}, err
	}

	var env PayMockWebhookEnvelope
	if err := json.Unmarshal(rawBody, &env); err != nil {
		return WebhookResult{}, ErrInvalidPayload
	}

	eventType := strings.TrimSpace(env.Type)
	if eventType == "" {
		eventType = strings.TrimSpace(eventHeader)
	}

	if eventType == "webhook.ping" {
		return WebhookResult{
			ProviderTxID: env.ID,
			Idempotent:   true,
			Message:      "pong: paymock webhook signature verified",
		}, nil
	}

	tenantID, err := uuid.Parse(strings.TrimSpace(env.Data.Metadata.TenantID))
	if err != nil || tenantID == uuid.Nil {
		return WebhookResult{}, ErrInvalidPayload
	}

	invoiceID, _ := uuid.Parse(strings.TrimSpace(env.Data.Metadata.InvoiceID))
	if invoiceID == uuid.Nil && env.Data.ID != "" {
		_ = db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT id FROM invoices WHERE provider_payment_id = $1 LIMIT 1`, env.Data.ID).Scan(&invoiceID)
		})
	}
	if invoiceID == uuid.Nil {
		return WebhookResult{}, ErrInvoiceNotFound
	}

	// PayMock generates a new envelope ID on resend while keeping data.id + type stable.
	stableTxID := fmt.Sprintf("%s:%s", strings.TrimSpace(env.Data.ID), eventType)
	if strings.TrimSpace(env.Data.ID) == "" {
		stableTxID = env.ID
	}

	switch eventType {
	case "payment.succeeded":
		paidAt := time.Now().UTC()
		if env.Data.PaidAt != nil {
			paidAt = *env.Data.PaidAt
		}
		return s.recordVerifiedPayment(ctx, PaymentWebhookPayload{
			TenantID:     tenantID,
			InvoiceID:    invoiceID,
			ProviderTxID: stableTxID,
			Amount:       env.Data.Amount,
			PaidAt:       paidAt,
		}, "PayMock Studio")

	case "payment.expired":
		var latestStatus string
		err := db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
			_, _ = tx.Exec(ctx, `
				UPDATE invoices
				SET status = 'EXPIRED', version = version + 1, updated_at = NOW()
				WHERE id = $1 AND status = 'UNPAID'
			`, invoiceID)
			return tx.QueryRow(ctx, `SELECT status FROM invoices WHERE id = $1`, invoiceID).Scan(&latestStatus)
		})
		if err != nil {
			return WebhookResult{}, err
		}
		return WebhookResult{
			InvoiceID:     invoiceID,
			ProviderTxID:  stableTxID,
			InvoiceStatus: latestStatus,
			Idempotent:    false,
			Message:       fmt.Sprintf("paymock event %s processed; status=%s", eventType, latestStatus),
		}, nil

	default:
		return WebhookResult{
			InvoiceID:    invoiceID,
			ProviderTxID: stableTxID,
			Idempotent:   true,
			Message:      fmt.Sprintf("paymock event %s acknowledged", eventType),
		}, nil
	}
}

func (s *Service) recordVerifiedPayment(ctx context.Context, payload PaymentWebhookPayload, sourceLabel string) (WebhookResult, error) {
	var result WebhookResult
	for attempt := 1; attempt <= maxCASAttempts; attempt++ {
		err := db.WithTenantTx(ctx, s.pool, payload.TenantID, func(tx pgx.Tx) error {
			// 1. Fast idempotency check by provider_tx_id.
			var existingLedgerID uuid.UUID
			err := tx.QueryRow(ctx, `
				SELECT id FROM ledger_entries WHERE provider_tx_id = $1 LIMIT 1
			`, payload.ProviderTxID).Scan(&existingLedgerID)
			if err == nil {
				var currentStatus string
				_ = tx.QueryRow(ctx, `SELECT status FROM invoices WHERE id = $1`, payload.InvoiceID).Scan(&currentStatus)
				result = WebhookResult{
					InvoiceID:     payload.InvoiceID,
					ProviderTxID:  payload.ProviderTxID,
					InvoiceStatus: currentStatus,
					Idempotent:    true,
					Message:       "duplicate webhook ignored (provider_tx_id already recorded)",
				}
				return nil
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}

			// 2. Read current invoice status and optimistic lock version.
			var currentStatus string
			var totalAmount int64
			var studentID uuid.UUID
			var version int
			err = tx.QueryRow(ctx, `
				SELECT status, total_amount, student_id, version
				FROM invoices
				WHERE id = $1
			`, payload.InvoiceID).Scan(&currentStatus, &totalAmount, &studentID, &version)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrInvoiceNotFound
				}
				return err
			}

			if payload.Amount < totalAmount {
				return ErrInsufficientAmount
			}

			var nextStatus string
			var ledgerDesc string
			switch currentStatus {
			case InvoiceStatusUnpaid:
				nextStatus = InvoiceStatusPaid
				ledgerDesc = fmt.Sprintf("Pembayaran UKT terverifikasi %s (tx: %s)", sourceLabel, payload.ProviderTxID)
			case InvoiceStatusExpired:
				nextStatus = InvoiceStatusLatePaymentReview
				ledgerDesc = fmt.Sprintf("Pembayaran masuk setelah kedaluwarsa — LATE_PAYMENT_REVIEW (tx: %s)", payload.ProviderTxID)
			case InvoiceStatusPaid, InvoiceStatusLatePaymentReview:
				var sameTxRecorded bool
				if chkErr := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM ledger_entries WHERE provider_tx_id = $1)`, payload.ProviderTxID).Scan(&sameTxRecorded); chkErr == nil && sameTxRecorded {
					return errIdempotentHit
				}
				return ErrInvoiceAlreadyPaid
			case InvoiceStatusCancelled:
				return ErrInvoiceCancelled
			default:
				return ErrInvalidPayload
			}

			// 3. Append immutable CREDIT row (unique index on (tenant_id, provider_tx_id) guards concurrent duplicates).
			_, err = tx.Exec(ctx, `
				INSERT INTO ledger_entries (tenant_id, invoice_id, student_id, entry_type, amount, provider_tx_id, description)
				VALUES ($1, $2, $3, 'CREDIT', $4, $5, $6)
			`, payload.TenantID, payload.InvoiceID, studentID, payload.Amount, payload.ProviderTxID, ledgerDesc)
			if err != nil {
				var pgErr *pgconn.PgError
				if errors.As(err, &pgErr) && pgErr.Code == "23505" {
					return errIdempotentHit
				}
				return err
			}

			// 4. Optimistic Compare-And-Swap status transition.
			tag, err := tx.Exec(ctx, `
				UPDATE invoices
				SET status = $1, version = version + 1, updated_at = NOW()
				WHERE id = $2 AND version = $3
			`, nextStatus, payload.InvoiceID, version)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return errVersionConflict
			}

			result = WebhookResult{
				InvoiceID:     payload.InvoiceID,
				ProviderTxID:  payload.ProviderTxID,
				InvoiceStatus: nextStatus,
				Idempotent:    false,
				Message:       fmt.Sprintf("payment recorded as CREDIT; invoice transitioned to %s", nextStatus),
			}
			return nil
		})

		if err == nil {
			return result, nil
		}
		if errors.Is(err, errIdempotentHit) {
			latestStatus := ""
			if inv, lookupErr := s.GetInvoiceByID(ctx, payload.TenantID, payload.InvoiceID); lookupErr == nil {
				latestStatus = inv.Status
			}
			return WebhookResult{
				InvoiceID:     payload.InvoiceID,
				ProviderTxID:  payload.ProviderTxID,
				InvoiceStatus: latestStatus,
				Idempotent:    true,
				Message:       "concurrent duplicate webhook caught by unique index (0 double-credit)",
			}, nil
		}
		if errors.Is(err, errVersionConflict) {
			continue
		}
		return WebhookResult{}, err
	}

	return WebhookResult{}, fmt.Errorf("optimistic lock conflict after %d attempts", maxCASAttempts)
}

// ExpireOverdueInvoicesForTenant transitions UNPAID invoices past expires_at to EXPIRED
// using optimistic CAS (version check) so it can never overwrite a concurrent PAID transition.
func (s *Service) ExpireOverdueInvoicesForTenant(ctx context.Context, tenantID uuid.UUID) (int, error) {
	expiredCount := 0
	err := db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		type candidate struct {
			id      uuid.UUID
			version int
		}
		rows, err := tx.Query(ctx, `
			SELECT id, version
			FROM invoices
			WHERE status = 'UNPAID' AND expires_at <= NOW()
		`)
		if err != nil {
			return err
		}
		var list []candidate
		for rows.Next() {
			var c candidate
			if err := rows.Scan(&c.id, &c.version); err != nil {
				rows.Close()
				return err
			}
			list = append(list, c)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()

		for _, c := range list {
			tag, err := tx.Exec(ctx, `
				UPDATE invoices
				SET status = 'EXPIRED', version = version + 1, updated_at = NOW()
				WHERE id = $1 AND status = 'UNPAID' AND version = $2
			`, c.id, c.version)
			if err != nil {
				return err
			}
			expiredCount += int(tag.RowsAffected())
		}
		return nil
	})
	return expiredCount, err
}

// HasPaidInvoice is the cross-module contract consumed by enrollment.Service (PRD F-2.2 & F-3).
func (s *Service) HasPaidInvoice(ctx context.Context, tenantID, studentID, termID uuid.UUID) (bool, error) {
	var paid bool
	err := db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT EXISTS(
				SELECT 1
				FROM invoices
				WHERE student_id = $1 AND term_id = $2 AND status = 'PAID'
			)
		`, studentID, termID).Scan(&paid)
	})
	return paid, err
}

func (s *Service) GetInvoiceByID(ctx context.Context, tenantID, invoiceID uuid.UUID) (Invoice, error) {
	var inv Invoice
	err := db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		return scanInvoice(tx.QueryRow(ctx, baseInvoiceSelect+` WHERE i.id = $1`, invoiceID), &inv)
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Invoice{}, ErrInvoiceNotFound
		}
		return Invoice{}, err
	}
	return inv, nil
}

func (s *Service) ListStudentInvoices(ctx context.Context, tenantID, studentID uuid.UUID) ([]Invoice, error) {
	items := []Invoice{}
	err := db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, baseInvoiceSelect+`
			WHERE i.student_id = $1
			ORDER BY
				CASE i.status WHEN 'CANCELLED' THEN 1 ELSE 0 END,
				i.created_at DESC
		`, studentID)
		if err != nil {
			return err
		}
		defer rows.Close()
		items, err = scanInvoices(rows)
		return err
	})
	return items, err
}

func (s *Service) ListTenantInvoices(ctx context.Context, tenantID uuid.UUID) ([]Invoice, error) {
	items := []Invoice{}
	err := db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, baseInvoiceSelect+`
			WHERE u.email NOT LIKE 'loadtest-%'
			ORDER BY
				CASE i.status WHEN 'CANCELLED' THEN 1 ELSE 0 END,
				i.created_at DESC
			LIMIT 100
		`)
		if err != nil {
			return err
		}
		defer rows.Close()
		items, err = scanInvoices(rows)
		return err
	})
	return items, err
}

func (s *Service) ListStudentLedger(ctx context.Context, tenantID, studentID uuid.UUID) ([]LedgerEntry, error) {
	items := []LedgerEntry{}
	err := db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id, tenant_id, invoice_id, student_id, entry_type, amount, provider_tx_id, description, created_at
			FROM ledger_entries
			WHERE student_id = $1
			ORDER BY created_at DESC, id DESC
			LIMIT 100
		`, studentID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var le LedgerEntry
			if err := rows.Scan(&le.ID, &le.TenantID, &le.InvoiceID, &le.StudentID, &le.EntryType, &le.Amount, &le.ProviderTxID, &le.Description, &le.CreatedAt); err != nil {
				return err
			}
			items = append(items, le)
		}
		return rows.Err()
	})
	return items, err
}

func (s *Service) ListInvoiceLedger(ctx context.Context, tenantID, invoiceID uuid.UUID) ([]LedgerEntry, error) {
	items := []LedgerEntry{}
	err := db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id, tenant_id, invoice_id, student_id, entry_type, amount, provider_tx_id, description, created_at
			FROM ledger_entries
			WHERE invoice_id = $1
			ORDER BY created_at ASC, id ASC
		`, invoiceID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var le LedgerEntry
			if err := rows.Scan(&le.ID, &le.TenantID, &le.InvoiceID, &le.StudentID, &le.EntryType, &le.Amount, &le.ProviderTxID, &le.Description, &le.CreatedAt); err != nil {
				return err
			}
			items = append(items, le)
		}
		return rows.Err()
	})
	return items, err
}

// RunSimulatorAction executes the 5 local-first payment gateway test scenarios (PRD F-5.2).
func (s *Service) RunSimulatorAction(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string, req SimulatorActionRequest) (SimulatorActionResult, error) {
	if !s.enableDemoMode {
		return SimulatorActionResult{}, ErrDemoModeDisabled
	}

	action := strings.ToUpper(strings.TrimSpace(req.Action))
	if action == SimActionResetUnpaid {
		return s.simulateResetUnpaid(ctx, tenantID, actorID, actorRole, req)
	}

	inv, err := s.resolveSimulatorInvoice(ctx, tenantID, actorID, actorRole, req.InvoiceID)
	if err != nil {
		return SimulatorActionResult{}, err
	}

	switch action {
	case SimActionPaySuccess:
		// If active provider is PayMock Studio and invoice has a PayMock payment ID, trigger the real PayMock simulation API!
		if s.payMock != nil && s.provider.Name() == "paymock" && inv.ProviderPaymentID != nil && *inv.ProviderPaymentID != "" {
			simErr := s.payMock.SimulatePayment(ctx, *inv.ProviderPaymentID, "succeed", "")
			if simErr != nil {
				return SimulatorActionResult{}, simErr
			}
			// Wait briefly for PayMock async webhook delivery back to /api/v1/webhooks/paymock.
			latest := inv
			for i := 0; i < 10; i++ {
				time.Sleep(250 * time.Millisecond)
				if refreshed, gErr := s.GetInvoiceByID(ctx, tenantID, inv.ID); gErr == nil {
					latest = refreshed
					if refreshed.Status == InvoiceStatusPaid || refreshed.Status == InvoiceStatusLatePaymentReview {
						break
					}
				}
			}
			credits, _ := s.countInvoiceCredits(ctx, tenantID, inv.ID)
			return SimulatorActionResult{
				Action:       action,
				Summary:      fmt.Sprintf("Simulasi bayar sukses dipicu langsung ke PayMock Studio (%s). Status tagihan kini %s (Total CREDIT = %d).", *inv.ProviderPaymentID, latest.Status, credits),
				ProviderTxID: *inv.ProviderPaymentID + ":payment.succeeded",
				CreditCount:  credits,
				Invoice:      &latest,
				Attempts: []SimulatorAttempt{{
					Attempt:    1,
					HTTPStatus: 200,
					Idempotent: false,
					Status:     latest.Status,
					Detail:     "Triggered PayMock Studio /simulate -> webhook X-PayMock-Signature",
				}},
				SignatureUsed: "PayMock X-PayMock-Signature (t=...,v1=...)",
			}, nil
		}

		txID := fmt.Sprintf("SIM-PAY-%s", strings.ToUpper(uuid.NewString()[:8]))
		raw, sig, err := s.buildSignedWebhook(tenantID, inv.ID, txID, inv.TotalAmount)
		if err != nil {
			return SimulatorActionResult{}, err
		}
		whRes, whErr := s.dispatchSimulatorWebhook(ctx, raw, sig)
		attempt := toAttempt(1, whRes, whErr)
		latest, _ := s.GetInvoiceByID(ctx, tenantID, inv.ID)
		credits, _ := s.countInvoiceCredits(ctx, tenantID, inv.ID)
		summary := fmt.Sprintf("Webhook valid (%s) berhasil diproses. Status tagihan kini %s.", txID, latest.Status)
		if whErr != nil {
			summary = fmt.Sprintf("Webhook ditolak: %s (status tagihan tetap %s).", whErr.Error(), latest.Status)
		}
		return SimulatorActionResult{
			Action:        action,
			Summary:       summary,
			ProviderTxID:  txID,
			CreditCount:   credits,
			Invoice:       &latest,
			Attempts:      []SimulatorAttempt{attempt},
			SignatureUsed: sig[:16] + "…",
		}, nil

	case SimActionDuplicate5x:
		txID := fmt.Sprintf("SIM-DUP5X-%s", strings.ToUpper(uuid.NewString()[:8]))
		raw, sig, err := s.buildSignedWebhook(tenantID, inv.ID, txID, inv.TotalAmount)
		if err != nil {
			return SimulatorActionResult{}, err
		}

		const burst = 5
		attempts := make([]SimulatorAttempt, burst)
		var wg sync.WaitGroup
		wg.Add(burst)
		for i := 0; i < burst; i++ {
			idx := i
			go func() {
				defer wg.Done()
				res, wErr := s.dispatchSimulatorWebhook(ctx, raw, sig)
				attempts[idx] = toAttempt(idx+1, res, wErr)
			}()
		}
		wg.Wait()

		processedCount := 0
		idempotentCount := 0
		for _, a := range attempts {
			if a.HTTPStatus == 200 {
				if a.Idempotent {
					idempotentCount++
				} else {
					processedCount++
				}
			}
		}

		latest, _ := s.GetInvoiceByID(ctx, tenantID, inv.ID)
		credits, _ := s.countInvoiceCredits(ctx, tenantID, inv.ID)
		return SimulatorActionResult{
			Action:       action,
			Summary:      fmt.Sprintf("5 webhook paralel dengan provider_tx_id %s dikirim serentak: %d diproses, %d ditahan idempotensi. Total baris CREDIT di buku besar = %d.", txID, processedCount, idempotentCount, credits),
			ProviderTxID: txID,
			CreditCount:  credits,
			Invoice:      &latest,
			Attempts:     attempts,
			SignatureUsed: sig[:16] + "…",
		}, nil

	case SimActionPayAfterExpired:
		// Force invoice into EXPIRED first to reproduce the cron-expiry vs late-payment race condition.
		err := db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
			_, execErr := tx.Exec(ctx, `
				UPDATE invoices
				SET status = 'EXPIRED', expires_at = NOW() - INTERVAL '5 minutes', version = version + 1, updated_at = NOW()
				WHERE id = $1 AND status IN ('UNPAID', 'EXPIRED')
			`, inv.ID)
			return execErr
		})
		if err != nil {
			return SimulatorActionResult{}, err
		}

		txID := fmt.Sprintf("SIM-LATE-%s", strings.ToUpper(uuid.NewString()[:8]))
		raw, sig, err := s.buildSignedWebhook(tenantID, inv.ID, txID, inv.TotalAmount)
		if err != nil {
			return SimulatorActionResult{}, err
		}
		whRes, whErr := s.dispatchSimulatorWebhook(ctx, raw, sig)
		attempt := toAttempt(1, whRes, whErr)
		latest, _ := s.GetInvoiceByID(ctx, tenantID, inv.ID)
		credits, _ := s.countInvoiceCredits(ctx, tenantID, inv.ID)
		summary := fmt.Sprintf("Tagihan sempat EXPIRED, lalu webhook sah (%s) masuk. Dana tetap tercatat CREDIT dan status dialihkan ke %s (version=%d).", txID, latest.Status, latest.Version)
		if whErr != nil {
			summary = fmt.Sprintf("Simulasi gagal: %s (reset tagihan ke UNPAID dulu jika sudah lunas).", whErr.Error())
		}
		return SimulatorActionResult{
			Action:        action,
			Summary:       summary,
			ProviderTxID:  txID,
			CreditCount:   credits,
			Invoice:       &latest,
			Attempts:      []SimulatorAttempt{attempt},
			SignatureUsed: sig[:16] + "…",
		}, nil

	case SimActionInvalidSig:
		txID := fmt.Sprintf("SIM-FORGED-%s", strings.ToUpper(uuid.NewString()[:8]))
		raw, _, err := s.buildSignedWebhook(tenantID, inv.ID, txID, inv.TotalAmount)
		if err != nil {
			return SimulatorActionResult{}, err
		}
		fakeSig := strings.Repeat("deadbeef", 8)
		whRes, whErr := s.dispatchSimulatorWebhook(ctx, raw, fakeSig)
		attempt := toAttempt(1, whRes, whErr)
		latest, _ := s.GetInvoiceByID(ctx, tenantID, inv.ID)
		credits, _ := s.countInvoiceCredits(ctx, tenantID, inv.ID)
		return SimulatorActionResult{
			Action:        action,
			Summary:       fmt.Sprintf("Webhook bertanda tangan palsu ditolak dengan HTTP %d (%s). Baris CREDIT tetap %d.", attempt.HTTPStatus, attempt.Detail, credits),
			ProviderTxID:  txID,
			CreditCount:   credits,
			Invoice:       &latest,
			Attempts:      []SimulatorAttempt{attempt},
			SignatureUsed: fakeSig[:16] + "… (PALSU)",
		}, nil

	default:
		return SimulatorActionResult{}, ErrUnknownAction
	}
}

// simulateResetUnpaid preserves strict append-only immutability on ledger_entries by writing a REVERSAL
// entry on the cancelled invoice and issuing a fresh UNPAID invoice with a new DEBIT row.
func (s *Service) simulateResetUnpaid(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string, req SimulatorActionRequest) (SimulatorActionResult, error) {
	amount := req.Amount
	if amount <= 0 {
		amount = defaultTuitionAmount
	}

	var targetStudentID uuid.UUID
	if strings.EqualFold(actorRole, "mahasiswa") {
		targetStudentID = actorID
	} else if req.InvoiceID != uuid.Nil {
		if existing, err := s.GetInvoiceByID(ctx, tenantID, req.InvoiceID); err == nil {
			targetStudentID = existing.StudentID
			if req.Amount <= 0 {
				amount = existing.TotalAmount
			}
		}
	}

	var newInvoiceID uuid.UUID
	err := db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		if targetStudentID == uuid.Nil {
			if err := tx.QueryRow(ctx, `
				SELECT id FROM users
				WHERE role = 'mahasiswa' AND email NOT LIKE 'loadtest-%'
				ORDER BY created_at ASC LIMIT 1
			`).Scan(&targetStudentID); err != nil {
				return ErrInvoiceNotFound
			}
		}

		var termID uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT id FROM academic_terms WHERE is_active = TRUE LIMIT 1`).Scan(&termID); err != nil {
			return ErrActiveTermNotFound
		}

		// Cancel any active invoice for this student+term and append a REVERSAL row (immutable ledger).
		var oldID uuid.UUID
		var oldAmount int64
		var oldStatus string
		err := tx.QueryRow(ctx, `
			SELECT id, total_amount, status
			FROM invoices
			WHERE student_id = $1 AND term_id = $2 AND status <> 'CANCELLED'
			FOR UPDATE
		`, targetStudentID, termID).Scan(&oldID, &oldAmount, &oldStatus)
		if err == nil {
			if req.Amount <= 0 {
				amount = oldAmount
			}
			if _, err := tx.Exec(ctx, `
				UPDATE invoices SET status = 'CANCELLED', version = version + 1, updated_at = NOW()
				WHERE id = $1
			`, oldID); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO ledger_entries (tenant_id, invoice_id, student_id, entry_type, amount, description)
				VALUES ($1, $2, $3, 'REVERSAL', $4, $5)
			`, tenantID, oldID, targetStudentID, oldAmount, fmt.Sprintf("Reversal demo reset dari status %s untuk penerbitan tagihan baru", oldStatus)); err != nil {
				return err
			}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		invoiceID := uuid.New()
		var studentName, studentEmail string
		_ = tx.QueryRow(ctx, `SELECT COALESCE(full_name, email), email FROM users WHERE id = $1`, targetStudentID).Scan(&studentName, &studentEmail)
		provRes, err := s.provider.CreateInvoice(ctx, ProviderInvoiceInput{
			TenantID:      tenantID,
			InvoiceID:     invoiceID,
			StudentID:     targetStudentID,
			CustomerName:  studentName,
			CustomerEmail: studentEmail,
			Description:   "Tagihan UKT Semester Aktif (Demo Reset)",
			Amount:        amount,
			ExpiresAt:     time.Now().UTC().Add(defaultExpiryHours * time.Hour),
		})
		if err != nil {
			return err
		}

		var provPayID, checkoutURL *string
		if provRes.ProviderPaymentID != "" {
			v := provRes.ProviderPaymentID
			provPayID = &v
		}
		if provRes.CheckoutURL != "" {
			v := provRes.CheckoutURL
			checkoutURL = &v
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO invoices (id, tenant_id, student_id, term_id, total_amount, status, provider_va_number, provider_payment_id, checkout_url, expires_at, version)
			VALUES ($1, $2, $3, $4, $5, 'UNPAID', $6, $7, $8, $9, 1)
		`, invoiceID, tenantID, targetStudentID, termID, amount, provRes.VANumber, provPayID, checkoutURL, provRes.ExpiresAt); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO ledger_entries (tenant_id, invoice_id, student_id, entry_type, amount, description)
			VALUES ($1, $2, $3, 'DEBIT', $4, 'Penerbitan ulang tagihan UKT semester aktif (Demo Reset)')
		`, tenantID, invoiceID, targetStudentID, amount); err != nil {
			return err
		}

		newInvoiceID = invoiceID
		return nil
	})
	if err != nil {
		return SimulatorActionResult{}, err
	}

	latest, _ := s.GetInvoiceByID(ctx, tenantID, newInvoiceID)
	return SimulatorActionResult{
		Action:      SimActionResetUnpaid,
		Summary:     fmt.Sprintf("Tagihan baru diterbitkan (UNPAID, VA %s). Tagihan sebelumnya dibatalkan secara append-only dengan baris REVERSAL tanpa mengubah/menghapus buku besar.", latest.ProviderVANumber),
		CreditCount: 0,
		Invoice:     &latest,
	}, nil
}

func (s *Service) resolveSimulatorInvoice(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string, invoiceID uuid.UUID) (Invoice, error) {
	if invoiceID != uuid.Nil {
		inv, err := s.GetInvoiceByID(ctx, tenantID, invoiceID)
		if err != nil {
			return Invoice{}, err
		}
		if strings.EqualFold(actorRole, "mahasiswa") && inv.StudentID != actorID {
			return Invoice{}, ErrForbiddenInvoice
		}
		return inv, nil
	}

	if strings.EqualFold(actorRole, "mahasiswa") {
		list, err := s.ListStudentInvoices(ctx, tenantID, actorID)
		if err != nil {
			return Invoice{}, err
		}
		for _, inv := range list {
			if inv.Status != InvoiceStatusCancelled {
				return inv, nil
			}
		}
		return Invoice{}, ErrInvoiceNotFound
	}

	list, err := s.ListTenantInvoices(ctx, tenantID)
	if err != nil {
		return Invoice{}, err
	}
	for _, inv := range list {
		if inv.Status != InvoiceStatusCancelled {
			return inv, nil
		}
	}
	return Invoice{}, ErrInvoiceNotFound
}

func (s *Service) buildSignedWebhook(tenantID, invoiceID uuid.UUID, providerTxID string, amount int64) ([]byte, string, error) {
	if s.provider.Name() == "paymock" {
		env := PayMockWebhookEnvelope{
			ID:        "evt_sim_" + strings.ToLower(uuid.NewString()[:8]),
			Type:      "payment.succeeded",
			Created:   time.Now().Unix(),
			ProjectID: "proj_demo_store",
			Data: payMockPaymentResponse{
				ID:     providerTxID,
				Amount: amount,
				Status: "SUCCEEDED",
			},
		}
		env.Data.Metadata.TenantID = tenantID.String()
		env.Data.Metadata.InvoiceID = invoiceID.String()
		raw, err := json.Marshal(env)
		if err != nil {
			return nil, "", err
		}
		return raw, s.provider.SignWebhook(raw), nil
	}

	payload := PaymentWebhookPayload{
		TenantID:     tenantID,
		InvoiceID:    invoiceID,
		ProviderTxID: providerTxID,
		Amount:       amount,
		PaidAt:       time.Now().UTC(),
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, "", err
	}
	return raw, s.provider.SignWebhook(raw), nil
}

func (s *Service) dispatchSimulatorWebhook(ctx context.Context, raw []byte, sig string) (WebhookResult, error) {
	if s.provider.Name() == "paymock" {
		return s.ProcessPayMockWebhook(ctx, raw, sig, "payment.succeeded")
	}
	return s.ProcessPaymentWebhook(ctx, raw, sig)
}

func (s *Service) countInvoiceCredits(ctx context.Context, tenantID, invoiceID uuid.UUID) (int, error) {
	var count int
	err := db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT count(*) FROM ledger_entries WHERE invoice_id = $1 AND entry_type = 'CREDIT'
		`, invoiceID).Scan(&count)
	})
	return count, err
}

func toAttempt(idx int, res WebhookResult, err error) SimulatorAttempt {
	if err == nil {
		return SimulatorAttempt{
			Attempt:    idx,
			HTTPStatus: 200,
			Idempotent: res.Idempotent,
			Status:     res.InvoiceStatus,
			Detail:     res.Message,
		}
	}
	status := 500
	switch {
	case errors.Is(err, ErrInvalidSignature), errors.Is(err, ErrSignatureExpired):
		status = 401
	case errors.Is(err, ErrInvoiceNotFound):
		status = 404
	case errors.Is(err, ErrInvoiceAlreadyPaid), errors.Is(err, ErrInvoiceCancelled):
		status = 409
	case errors.Is(err, ErrInsufficientAmount):
		status = 422
	case errors.Is(err, ErrInvalidPayload):
		status = 400
	}
	return SimulatorAttempt{
		Attempt:    idx,
		HTTPStatus: status,
		Detail:     err.Error(),
	}
}

const baseInvoiceSelect = `
	SELECT i.id, i.tenant_id, i.student_id,
	       COALESCE(u.full_name, u.email), u.email, u.nim,
	       i.term_id, COALESCE(t.code, ''), COALESCE(t.name, ''),
	       i.total_amount, i.status, COALESCE(i.provider_va_number, ''),
	       i.provider_payment_id, i.checkout_url,
	       i.expires_at, i.version, i.created_at,
	       COALESCE((SELECT SUM(amount) FROM ledger_entries le WHERE le.invoice_id = i.id AND le.entry_type = 'DEBIT'), 0) AS total_debit,
	       COALESCE((SELECT SUM(amount) FROM ledger_entries le WHERE le.invoice_id = i.id AND le.entry_type = 'CREDIT'), 0) AS total_credit,
	       COALESCE((SELECT SUM(amount) FROM ledger_entries le WHERE le.invoice_id = i.id AND le.entry_type = 'REVERSAL'), 0) AS total_reversal
	FROM invoices i
	JOIN users u ON u.id = i.student_id
	LEFT JOIN academic_terms t ON t.id = i.term_id
`

func scanInvoice(row pgx.Row, inv *Invoice) error {
	if err := row.Scan(
		&inv.ID, &inv.TenantID, &inv.StudentID,
		&inv.StudentName, &inv.StudentEmail, &inv.StudentNIM,
		&inv.TermID, &inv.TermCode, &inv.TermName,
		&inv.TotalAmount, &inv.Status, &inv.ProviderVANumber,
		&inv.ProviderPaymentID, &inv.CheckoutURL,
		&inv.ExpiresAt, &inv.Version, &inv.CreatedAt,
		&inv.TotalDebit, &inv.TotalCredit, &inv.TotalReversal,
	); err != nil {
		return err
	}
	if inv.Status == InvoiceStatusCancelled {
		inv.BalanceDue = 0
	} else {
		bal := inv.TotalDebit - inv.TotalCredit
		if bal < 0 {
			bal = 0
		}
		inv.BalanceDue = bal
	}
	return nil
}

func scanInvoices(rows pgx.Rows) ([]Invoice, error) {
	items := []Invoice{}
	for rows.Next() {
		var inv Invoice
		if err := scanInvoice(rows, &inv); err != nil {
			return nil, err
		}
		items = append(items, inv)
	}
	return items, rows.Err()
}
