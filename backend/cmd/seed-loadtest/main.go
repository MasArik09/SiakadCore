package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"github.com/siakadcore/backend/internal/modules/billing"
	"github.com/siakadcore/backend/internal/modules/enrollment"
	"github.com/siakadcore/backend/internal/platform/auth"
	"github.com/siakadcore/backend/internal/platform/config"
	"github.com/siakadcore/backend/internal/platform/db"
	platformredis "github.com/siakadcore/backend/internal/platform/redis"
)

const (
	studentCount   = 500
	raceQuota      = 40
	tuitionAmount  = int64(4500000)
)

var (
	raceClassID = uuid.MustParse("99999999-9999-4999-8999-999999990040")
	raceTermID  = uuid.MustParse("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaa2026")
	prodiIF     = uuid.MustParse("11111111-1111-4111-8111-111111111101")
)

type loadtestConfig struct {
	TenantID       string   `json:"tenant_id"`
	TenantCode     string   `json:"tenant_code"`
	TermID         string   `json:"term_id"`
	ClassSectionID string   `json:"class_section_id"`
	Quota          int      `json:"quota"`
	Tokens         []string `json:"tokens"`
}

type webhookLoadtestConfig struct {
	TenantID         string `json:"tenant_id"`
	InvoiceID        string `json:"invoice_id"`
	ProviderTxID     string `json:"provider_tx_id"`
	RawBody          string `json:"raw_body"`
	ValidSignature   string `json:"valid_signature"`
	InvalidSignature string `json:"invalid_signature"`
}

func main() {
	cfg := config.Load()
	ctx := context.Background()

	outPath := os.Getenv("LOADTEST_OUT_PATH")
	if outPath == "" {
		outPath = "../loadtest/tokens.json"
	}
	webhookOutPath := os.Getenv("WEBHOOK_LOADTEST_OUT_PATH")
	if webhookOutPath == "" {
		webhookOutPath = filepath.Join(filepath.Dir(outPath), "webhook_payload.json")
	}

	pool, err := db.NewPool(ctx, cfg.DatabaseAdminURL)
	if err != nil {
		log.Fatalf("connect postgres: %v", err)
	}
	defer pool.Close()

	rc, err := platformredis.NewClient(ctx, cfg.RedisAddr)
	if err != nil {
		log.Fatalf("connect redis: %v", err)
	}
	defer func() { _ = rc.Close() }()
	gatekeeper := enrollment.NewQuotaGatekeeper(rc)
	paymentProvider := billing.NewMockPaymentProvider(cfg.PaymentWebhookSecret)

	var tenantID uuid.UUID
	var tenantName string
	if err := pool.QueryRow(ctx, `SELECT id, name FROM tenants WHERE code = 'kampus-a'`).Scan(&tenantID, &tenantName); err != nil {
		log.Fatalf("lookup kampus-a (run seed first): %v", err)
	}

	var lecturerID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM users WHERE tenant_id = $1 AND role = 'dosen' LIMIT 1`, tenantID).Scan(&lecturerID); err != nil {
		log.Fatalf("lookup lecturer: %v", err)
	}

	var curriculumID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM curriculum_versions WHERE tenant_id = $1 ORDER BY created_at ASC LIMIT 1`, tenantID).Scan(&curriculumID); err != nil {
		log.Fatalf("lookup curriculum: %v", err)
	}

	var courseID uuid.UUID
	if err := pool.QueryRow(ctx, `
		INSERT INTO courses (tenant_id, curriculum_version_id, code, name, credits)
		VALUES ($1, $2, 'IF999', 'KRS Concurrency Race Lab', 2)
		ON CONFLICT (tenant_id, curriculum_version_id, code) DO UPDATE SET name = EXCLUDED.name
		RETURNING id
	`, tenantID, curriculumID).Scan(&courseID); err != nil {
		log.Fatalf("upsert race course: %v", err)
	}

	// Ensure deterministic race class exists and reset enrollments/quota for repeatable runs.
	if _, err := pool.Exec(ctx, `
		INSERT INTO class_sections (id, tenant_id, term_id, course_id, lecturer_id, section_code, day_of_week, start_time, end_time, quota, enrolled_count)
		VALUES ($1, $2, $3, $4, $5, 'RACE-A', 5, '08:00'::time, '10:00'::time, $6, 0)
		ON CONFLICT (tenant_id, term_id, course_id, section_code) DO UPDATE
		SET quota = EXCLUDED.quota, enrolled_count = 0
	`, raceClassID, tenantID, raceTermID, courseID, lecturerID, raceQuota); err != nil {
		log.Fatalf("upsert race class: %v", err)
	}

	if err := pool.QueryRow(ctx, `
		SELECT id FROM class_sections WHERE tenant_id = $1 AND term_id = $2 AND course_id = $3 AND section_code = 'RACE-A'
	`, tenantID, raceTermID, courseID).Scan(&raceClassID); err != nil {
		log.Fatalf("fetch race class id: %v", err)
	}

	if _, err := pool.Exec(ctx, `DELETE FROM enrollments WHERE class_section_id = $1`, raceClassID); err != nil {
		log.Fatalf("reset race enrollments: %v", err)
	}

	if err := gatekeeper.SetClassQuota(ctx, tenantID, raceClassID, raceQuota); err != nil {
		log.Fatalf("set redis race quota: %v", err)
	}

	// Reuse a single fast bcrypt hash for all 500 synthetic loadtest accounts.
	hashBytes, err := bcrypt.GenerateFromPassword([]byte("Loadtest123!"), bcrypt.MinCost)
	if err != nil {
		log.Fatalf("hash loadtest password: %v", err)
	}
	passwordHash := string(hashBytes)

	jwtMgr := auth.NewJWTManager(cfg.JWTSecret, time.Hour, 24*time.Hour)
	tokens := make([]string, 0, studentCount)

	for i := 1; i <= studentCount; i++ {
		email := fmt.Sprintf("loadtest-mhs-%03d@kampus-a.ac.id", i)
		fullName := fmt.Sprintf("Mahasiswa Loadtest %03d", i)
		nim := fmt.Sprintf("LT2026%04d", i)

		var uid uuid.UUID
		if err := pool.QueryRow(ctx, `
			INSERT INTO users (tenant_id, email, full_name, password_hash, role, program_study_id, advisor_id, nim, curriculum_version_id, last_ips)
			VALUES ($1, $2, $3, $4, 'mahasiswa', $5, $6, $7, $8, 3.50)
			ON CONFLICT (tenant_id, email) DO UPDATE
			SET full_name = EXCLUDED.full_name,
			    nim = EXCLUDED.nim,
			    curriculum_version_id = EXCLUDED.curriculum_version_id,
			    last_ips = EXCLUDED.last_ips
			RETURNING id
		`, tenantID, email, fullName, passwordHash, prodiIF, lecturerID, nim, curriculumID).Scan(&uid); err != nil {
			log.Fatalf("upsert loadtest user %s: %v", email, err)
		}

		// Ensure each loadtest student has a PAID tuition invoice for raceTermID so KRS Fase 3 checks pass.
		if err := ensurePaidLoadtestInvoice(ctx, pool, paymentProvider, tenantID, uid, raceTermID, i); err != nil {
			log.Fatalf("seed paid loadtest invoice %s: %v", email, err)
		}

		pair, err := jwtMgr.GeneratePair(auth.Subject{
			UserID:         uid,
			TenantID:       tenantID,
			TenantCode:     "kampus-a",
			TenantName:     tenantName,
			Role:           "mahasiswa",
			ProgramStudyID: &prodiIF,
			Email:          email,
			FullName:       fullName,
		})
		if err != nil {
			log.Fatalf("mint token %s: %v", email, err)
		}
		tokens = append(tokens, pair.AccessToken)
	}

	payload := loadtestConfig{
		TenantID:       tenantID.String(),
		TenantCode:     "kampus-a",
		TermID:         raceTermID.String(),
		ClassSectionID: raceClassID.String(),
		Quota:          raceQuota,
		Tokens:         tokens,
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		log.Fatalf("mkdir output dir: %v", err)
	}
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		log.Fatalf("marshal tokens json: %v", err)
	}
	if err := os.WriteFile(outPath, raw, 0o644); err != nil {
		log.Fatalf("write %s: %v", outPath, err)
	}

	// Prepare dedicated fresh UNPAID invoice + HMAC-signed payload for k6 webhook_idempotency.js (Fase 3.3).
	whCfg, err := prepareWebhookLoadtest(ctx, pool, paymentProvider, tenantID, lecturerID, curriculumID, passwordHash)
	if err != nil {
		log.Fatalf("prepare webhook loadtest: %v", err)
	}
	whRaw, err := json.MarshalIndent(whCfg, "", "  ")
	if err != nil {
		log.Fatalf("marshal webhook config: %v", err)
	}
	if err := os.WriteFile(webhookOutPath, whRaw, 0o644); err != nil {
		log.Fatalf("write %s: %v", webhookOutPath, err)
	}

	log.Printf("loadtest seed ready: %d PAID students, class %s (quota=%d), wrote %s and %s (invoice=%s)",
		studentCount, raceClassID, raceQuota, outPath, webhookOutPath, whCfg.InvoiceID)
}

func ensurePaidLoadtestInvoice(ctx context.Context, pool *pgxpool.Pool, provider billing.PaymentProvider, tenantID, studentID, termID uuid.UUID, idx int) error {
	var existingStatus string
	err := pool.QueryRow(ctx, `
		SELECT status FROM invoices
		WHERE tenant_id = $1 AND student_id = $2 AND term_id = $3 AND status <> 'CANCELLED'
		LIMIT 1
	`, tenantID, studentID, termID).Scan(&existingStatus)
	if err == nil && existingStatus == billing.InvoiceStatusPaid {
		return nil
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}

	invoiceID := uuid.New()
	provRes, err := provider.CreateInvoice(ctx, billing.ProviderInvoiceInput{
		TenantID:  tenantID,
		InvoiceID: invoiceID,
		StudentID: studentID,
		Amount:    tuitionAmount,
		ExpiresAt: time.Now().UTC().Add(72 * time.Hour),
	})
	if err != nil {
		return err
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO invoices (id, tenant_id, student_id, term_id, total_amount, status, provider_va_number, expires_at, version)
		VALUES ($1, $2, $3, $4, $5, 'PAID', $6, $7, 2)
	`, invoiceID, tenantID, studentID, termID, tuitionAmount, provRes.VANumber, provRes.ExpiresAt); err != nil {
		return err
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO ledger_entries (tenant_id, invoice_id, student_id, entry_type, amount, description)
		VALUES ($1, $2, $3, 'DEBIT', $4, 'Tagihan UKT Loadtest KRS')
	`, tenantID, invoiceID, studentID, tuitionAmount); err != nil {
		return err
	}

	txID := fmt.Sprintf("SEED-LT-UKT-%03d-%s", idx, strings.ToUpper(invoiceID.String()[:6]))
	_, err = pool.Exec(ctx, `
		INSERT INTO ledger_entries (tenant_id, invoice_id, student_id, entry_type, amount, provider_tx_id, description)
		VALUES ($1, $2, $3, 'CREDIT', $4, $5, 'Pelunasan UKT Loadtest KRS')
	`, tenantID, invoiceID, studentID, tuitionAmount, txID)
	return err
}

func prepareWebhookLoadtest(ctx context.Context, pool *pgxpool.Pool, provider billing.PaymentProvider, tenantID, lecturerID, curriculumID uuid.UUID, passwordHash string) (webhookLoadtestConfig, error) {
	var uid uuid.UUID
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (tenant_id, email, full_name, password_hash, role, program_study_id, advisor_id, nim, curriculum_version_id, last_ips)
		VALUES ($1, 'loadtest-webhook@kampus-a.ac.id', 'Mahasiswa Loadtest Webhook', $2, 'mahasiswa', $3, $4, 'LT2026WH01', $5, 3.50)
		ON CONFLICT (tenant_id, email) DO UPDATE SET full_name = EXCLUDED.full_name
		RETURNING id
	`, tenantID, passwordHash, prodiIF, lecturerID, curriculumID).Scan(&uid); err != nil {
		return webhookLoadtestConfig{}, err
	}

	// Cancel previous active invoice in append-only fashion so webhook_idempotency.js is repeatable.
	var oldID uuid.UUID
	var oldAmount int64
	if err := pool.QueryRow(ctx, `
		SELECT id, total_amount FROM invoices
		WHERE tenant_id = $1 AND student_id = $2 AND term_id = $3 AND status <> 'CANCELLED'
		LIMIT 1
	`, tenantID, uid, raceTermID).Scan(&oldID, &oldAmount); err == nil {
		if _, err := pool.Exec(ctx, `UPDATE invoices SET status = 'CANCELLED', version = version + 1, updated_at = NOW() WHERE id = $1`, oldID); err != nil {
			return webhookLoadtestConfig{}, err
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO ledger_entries (tenant_id, invoice_id, student_id, entry_type, amount, description)
			VALUES ($1, $2, $3, 'REVERSAL', $4, 'Append-only reset untuk k6 webhook_idempotency')
		`, tenantID, oldID, uid, oldAmount); err != nil {
			return webhookLoadtestConfig{}, err
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return webhookLoadtestConfig{}, err
	}

	invoiceID := uuid.New()
	provRes, err := provider.CreateInvoice(ctx, billing.ProviderInvoiceInput{
		TenantID:  tenantID,
		InvoiceID: invoiceID,
		StudentID: uid,
		Amount:    tuitionAmount,
		ExpiresAt: time.Now().UTC().Add(24 * time.Hour),
	})
	if err != nil {
		return webhookLoadtestConfig{}, err
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO invoices (id, tenant_id, student_id, term_id, total_amount, status, provider_va_number, expires_at, version)
		VALUES ($1, $2, $3, $4, $5, 'UNPAID', $6, $7, 1)
	`, invoiceID, tenantID, uid, raceTermID, tuitionAmount, provRes.VANumber, provRes.ExpiresAt); err != nil {
		return webhookLoadtestConfig{}, err
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO ledger_entries (tenant_id, invoice_id, student_id, entry_type, amount, description)
		VALUES ($1, $2, $3, 'DEBIT', $4, 'Tagihan UKT k6 Webhook Idempotency Test')
	`, tenantID, invoiceID, uid, tuitionAmount); err != nil {
		return webhookLoadtestConfig{}, err
	}

	txID := fmt.Sprintf("K6-WH-%s", strings.ToUpper(uuid.NewString()[:8]))
	whPayload := billing.PaymentWebhookPayload{
		TenantID:     tenantID,
		InvoiceID:    invoiceID,
		ProviderTxID: txID,
		Amount:       tuitionAmount,
		PaidAt:       time.Now().UTC(),
	}
	rawBody, err := json.Marshal(whPayload)
	if err != nil {
		return webhookLoadtestConfig{}, err
	}
	return webhookLoadtestConfig{
		TenantID:         tenantID.String(),
		InvoiceID:        invoiceID.String(),
		ProviderTxID:     txID,
		RawBody:          string(rawBody),
		ValidSignature:   provider.SignWebhook(rawBody),
		InvalidSignature: strings.Repeat("deadbeef", 8),
	}, nil
}
