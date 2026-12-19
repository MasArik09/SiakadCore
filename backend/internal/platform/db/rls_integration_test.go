package db_test

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/siakadcore/backend/internal/platform/db"
)

func TestRLSTenantIsolation(t *testing.T) {
	appURL := os.Getenv("DATABASE_URL")
	adminURL := os.Getenv("DATABASE_ADMIN_URL")
	if appURL == "" || adminURL == "" {
		t.Skip("skipping RLS integration test: set DATABASE_URL and DATABASE_ADMIN_URL to run")
	}

	ctx := context.Background()

	adminPool, err := db.NewPool(ctx, adminURL)
	if err != nil {
		t.Fatalf("connect admin pool: %v", err)
	}
	t.Cleanup(adminPool.Close)

	// Use MaxConns = 1 so every query reuses the exact same PostgreSQL backend connection,
	// explicitly proving set_config(..., true) does not leak tenant context across transactions.
	appCfg, err := pgxpool.ParseConfig(appURL)
	if err != nil {
		t.Fatalf("parse app db url: %v", err)
	}
	appCfg.MaxConns = 1
	appCfg.MinConns = 1
	appPool, err := pgxpool.NewWithConfig(ctx, appCfg)
	if err != nil {
		t.Fatalf("connect app pool: %v", err)
	}
	defer appPool.Close()

	roleName, err := db.VerifyNonSuperuser(ctx, appPool)
	if err != nil {
		t.Fatalf("app pool must use non-superuser role with NOBYPASSRLS: %v", err)
	}
	t.Logf("verified RLS-enforced role: %s", roleName)

	// Create 2 disposable test tenants via admin pool.
	tenantA := uuid.New()
	tenantB := uuid.New()
	codeA := "rls-test-a-" + tenantA.String()[:8]
	codeB := "rls-test-b-" + tenantB.String()[:8]

	_, err = adminPool.Exec(ctx, `
		INSERT INTO tenants (id, code, name, public_key_ed25519, encrypted_private_key)
		VALUES
			($1, $2, 'RLS Test Campus A', 'pub-a', 'enc-priv-a'),
			($3, $4, 'RLS Test Campus B', 'pub-b', 'enc-priv-b')
	`, tenantA, codeA, tenantB, codeB)
	if err != nil {
		t.Fatalf("seed test tenants: %v", err)
	}
	t.Cleanup(func() {
		cleanTx, err := adminPool.Begin(context.Background())
		if err != nil {
			t.Errorf("cleanup begin tx: %v", err)
			return
		}
		defer func() { _ = cleanTx.Rollback(context.Background()) }()
		if _, err := cleanTx.Exec(context.Background(), `SET LOCAL session_replication_role = replica`); err != nil {
			t.Errorf("cleanup set replication role: %v", err)
			return
		}
		if _, err := cleanTx.Exec(context.Background(), `DELETE FROM tenants WHERE id = ANY($1)`, []uuid.UUID{tenantA, tenantB}); err != nil {
			t.Errorf("cleanup test tenants: %v", err)
			return
		}
		if err := cleanTx.Commit(context.Background()); err != nil {
			t.Errorf("cleanup commit: %v", err)
		}
	})

	userA1 := uuid.New()
	userA2 := uuid.New()
	userB1 := uuid.New()
	_, err = adminPool.Exec(ctx, `
		INSERT INTO users (id, tenant_id, email, full_name, password_hash, role)
		VALUES
			($1, $2, 'a1@test.local', 'User A1', 'hash', 'admin_kampus'),
			($3, $2, 'a2@test.local', 'User A2', 'hash', 'mahasiswa'),
			($4, $5, 'b1@test.local', 'User B1', 'hash', 'admin_kampus')
	`, userA1, tenantA, userA2, userB1, tenantB)
	if err != nil {
		t.Fatalf("seed test users: %v", err)
	}

	t.Run("query without tenant context returns zero rows", func(t *testing.T) {
		var count int
		if err := appPool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&count); err != nil {
			t.Fatalf("query users without tenant context: %v", err)
		}
		if count != 0 {
			t.Fatalf("expected 0 rows without tenant context, got %d", count)
		}

		var tenantCount int
		if err := appPool.QueryRow(ctx, `SELECT count(*) FROM tenants`).Scan(&tenantCount); err != nil {
			t.Fatalf("query tenants without tenant context: %v", err)
		}
		if tenantCount != 0 {
			t.Fatalf("expected 0 tenant rows without tenant context, got %d", tenantCount)
		}
	})

	t.Run("SELECT * FROM users without WHERE returns only Tenant A", func(t *testing.T) {
		var emails []string
		err := db.WithTenantTx(ctx, appPool, tenantA, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `SELECT tenant_id, email FROM users ORDER BY email`)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var tid uuid.UUID
				var email string
				if err := rows.Scan(&tid, &email); err != nil {
					return err
				}
				if tid != tenantA {
					t.Errorf("data leak: expected tenant %s, got %s (%s)", tenantA, tid, email)
				}
				emails = append(emails, email)
			}
			return rows.Err()
		})
		if err != nil {
			t.Fatalf("WithTenantTx(A): %v", err)
		}
		if len(emails) != 2 || emails[0] != "a1@test.local" || emails[1] != "a2@test.local" {
			t.Fatalf("expected [a1@test.local a2@test.local], got %v", emails)
		}
	})

	t.Run("pooled connection does not retain Tenant A context after commit", func(t *testing.T) {
		var count int
		if err := appPool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&count); err != nil {
			t.Fatalf("query users after commit: %v", err)
		}
		if count != 0 {
			t.Fatalf("context leak on reused connection: expected 0 rows, got %d", count)
		}
	})

	t.Run("SELECT * FROM users without WHERE returns only Tenant B", func(t *testing.T) {
		var emails []string
		err := db.WithTenantTx(ctx, appPool, tenantB, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `SELECT tenant_id, email FROM users ORDER BY email`)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var tid uuid.UUID
				var email string
				if err := rows.Scan(&tid, &email); err != nil {
					return err
				}
				if tid != tenantB {
					t.Errorf("data leak: expected tenant %s, got %s (%s)", tenantB, tid, email)
				}
				emails = append(emails, email)
			}
			return rows.Err()
		})
		if err != nil {
			t.Fatalf("WithTenantTx(B): %v", err)
		}
		if len(emails) != 1 || emails[0] != "b1@test.local" {
			t.Fatalf("expected [b1@test.local], got %v", emails)
		}
	})

	t.Run("cross-tenant INSERT is rejected by RLS WITH CHECK", func(t *testing.T) {
		err := db.WithTenantTx(ctx, appPool, tenantA, func(tx pgx.Tx) error {
			_, execErr := tx.Exec(ctx, `
				INSERT INTO users (tenant_id, email, full_name, password_hash, role)
				VALUES ($1, 'intruder@test.local', 'Intruder', 'hash', 'admin_kampus')
			`, tenantB)
			return execErr
		})
		if err == nil {
			t.Fatal("expected RLS violation on cross-tenant INSERT, got nil")
		}
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Fatalf("expected PostgreSQL SQLSTATE 42501 (insufficient_privilege / RLS), got: %v", err)
		}
	})

	t.Run("cross-tenant UPDATE and DELETE affect zero rows even with exact UUID", func(t *testing.T) {
		err := db.WithTenantTx(ctx, appPool, tenantA, func(tx pgx.Tx) error {
			tag, err := tx.Exec(ctx, `UPDATE users SET full_name = 'Hacked' WHERE id = $1`, userB1)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 0 {
				t.Errorf("expected 0 rows updated, got %d", tag.RowsAffected())
			}

			tag, err = tx.Exec(ctx, `DELETE FROM users WHERE id = $1`, userB1)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 0 {
				t.Errorf("expected 0 rows deleted, got %d", tag.RowsAffected())
			}
			return nil
		})
		if err != nil {
			t.Fatalf("WithTenantTx(A) update/delete: %v", err)
		}
	})

	t.Run("tenants table is isolated to active tenant", func(t *testing.T) {
		var ids []uuid.UUID
		err := db.WithTenantTx(ctx, appPool, tenantA, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `SELECT id FROM tenants`)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var id uuid.UUID
				if err := rows.Scan(&id); err != nil {
					return err
				}
				ids = append(ids, id)
			}
			return rows.Err()
		})
		if err != nil {
			t.Fatalf("WithTenantTx(A) tenants: %v", err)
		}
		if len(ids) != 1 || ids[0] != tenantA {
			t.Fatalf("expected only tenant %s, got %v", tenantA, ids)
		}
	})

	t.Run("academic_terms table is strictly isolated per tenant", func(t *testing.T) {
		termA := uuid.New()
		termB := uuid.New()
		_, err := adminPool.Exec(ctx, `
			INSERT INTO academic_terms (id, tenant_id, code, name, is_active)
			VALUES
				($1, $2, 'RLS-2026A', 'Term Test A', TRUE),
				($3, $4, 'RLS-2026B', 'Term Test B', TRUE)
		`, termA, tenantA, termB, tenantB)
		if err != nil {
			t.Fatalf("seed test academic_terms: %v", err)
		}

		var unsetCount int
		if err := appPool.QueryRow(ctx, `SELECT count(*) FROM academic_terms`).Scan(&unsetCount); err != nil {
			t.Fatalf("query academic_terms without tenant context: %v", err)
		}
		if unsetCount != 0 {
			t.Fatalf("expected 0 academic_terms without tenant context, got %d", unsetCount)
		}

		var codes []string
		err = db.WithTenantTx(ctx, appPool, tenantA, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `SELECT code FROM academic_terms`)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var code string
				if err := rows.Scan(&code); err != nil {
					return err
				}
				codes = append(codes, code)
			}
			return rows.Err()
		})
		if err != nil {
			t.Fatalf("WithTenantTx(A) academic_terms: %v", err)
		}
		if len(codes) != 1 || codes[0] != "RLS-2026A" {
			t.Fatalf("expected only [RLS-2026A], got %v", codes)
		}
	})

	t.Run("billing invoices RLS and ledger_entries database immutability", func(t *testing.T) {
		termA := uuid.New()
		termB := uuid.New()
		invA := uuid.New()
		invB := uuid.New()
		_, err := adminPool.Exec(ctx, `
			INSERT INTO academic_terms (id, tenant_id, code, name, is_active)
			VALUES
				($1, $2, 'BILL-2026A', 'Bill Term A', FALSE),
				($3, $4, 'BILL-2026B', 'Bill Term B', FALSE)
		`, termA, tenantA, termB, tenantB)
		if err != nil {
			t.Fatalf("seed billing terms: %v", err)
		}

		_, err = adminPool.Exec(ctx, `
			INSERT INTO invoices (id, tenant_id, student_id, term_id, total_amount, status, provider_va_number, expires_at)
			VALUES
				($1, $2, $3, $4, 4500000, 'UNPAID', '8808000000000001', NOW() + INTERVAL '24 hours'),
				($5, $6, $7, $8, 5250000, 'UNPAID', '8808000000000002', NOW() + INTERVAL '24 hours')
		`, invA, tenantA, userA2, termA, invB, tenantB, userB1, termB)
		if err != nil {
			t.Fatalf("seed billing invoices: %v", err)
		}

		// 1. RLS isolates invoices across tenants without WHERE tenant_id.
		var gotInvoiceIDs []uuid.UUID
		err = db.WithTenantTx(ctx, appPool, tenantA, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `SELECT id FROM invoices`)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var id uuid.UUID
				if err := rows.Scan(&id); err != nil {
					return err
				}
				gotInvoiceIDs = append(gotInvoiceIDs, id)
			}
			return rows.Err()
		})
		if err != nil {
			t.Fatalf("WithTenantTx(A) invoices: %v", err)
		}
		if len(gotInvoiceIDs) != 1 || gotInvoiceIDs[0] != invA {
			t.Fatalf("expected only invoice %s for tenant A, got %v", invA, gotInvoiceIDs)
		}

		// 2. siakad_app_user must be denied UPDATE and DELETE on ledger_entries (GRANT SELECT, INSERT only).
		err = db.WithTenantTx(ctx, appPool, tenantA, func(tx pgx.Tx) error {
			_, execErr := tx.Exec(ctx, `UPDATE ledger_entries SET amount = 1 WHERE invoice_id = $1`, invA)
			return execErr
		})
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Fatalf("expected SQLSTATE 42501 on app UPDATE ledger_entries, got: %v", err)
		}

		err = db.WithTenantTx(ctx, appPool, tenantA, func(tx pgx.Tx) error {
			_, execErr := tx.Exec(ctx, `DELETE FROM ledger_entries WHERE invoice_id = $1`, invA)
			return execErr
		})
		pgErr = nil
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Fatalf("expected SQLSTATE 42501 on app DELETE ledger_entries, got: %v", err)
		}

		// 3. Even superuser UPDATE/DELETE on ledger_entries is blocked by prevent_append_only_mutation() trigger.
		tx, err := adminPool.Begin(ctx)
		if err != nil {
			t.Fatalf("admin begin tx: %v", err)
		}
		defer func() { _ = tx.Rollback(ctx) }()

		var entryID uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO ledger_entries (tenant_id, invoice_id, student_id, entry_type, amount, description)
			VALUES ($1, $2, $3, 'DEBIT', 4500000, 'Immutability test')
			RETURNING id
		`, tenantA, invA, userA2).Scan(&entryID); err != nil {
			t.Fatalf("admin insert ledger entry: %v", err)
		}

		if _, err := tx.Exec(ctx, `SAVEPOINT before_update`); err != nil {
			t.Fatalf("savepoint: %v", err)
		}
		_, err = tx.Exec(ctx, `UPDATE ledger_entries SET amount = 999 WHERE id = $1`, entryID)
		pgErr = nil
		if !errors.As(err, &pgErr) || pgErr.Code != "55000" {
			t.Fatalf("expected trigger SQLSTATE 55000 on admin UPDATE ledger_entries, got: %v", err)
		}
		if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT before_update`); err != nil {
			t.Fatalf("rollback savepoint: %v", err)
		}

		_, err = tx.Exec(ctx, `DELETE FROM ledger_entries WHERE id = $1`, entryID)
		pgErr = nil
		if !errors.As(err, &pgErr) || pgErr.Code != "55000" {
			t.Fatalf("expected trigger SQLSTATE 55000 on admin DELETE ledger_entries, got: %v", err)
		}
	})

	t.Run("grading audit_logs immutability, transcript_jobs RLS, and public verification function", func(t *testing.T) {
		jobA := uuid.New()
		jobB := uuid.New()
		auditA := uuid.New()

		_, err := adminPool.Exec(ctx, `
			INSERT INTO transcript_jobs (id, tenant_id, student_id, status, canonical_payload, payload_hash, signature_ed25519)
			VALUES
				($1, $2, $3, 'COMPLETED', '{"nim":"2026101001","gpa":3.75}'::jsonb, 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa', 'sig-a'),
				($4, $5, $6, 'COMPLETED', '{"nim":"2026201001","gpa":3.90}'::jsonb, 'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb', 'sig-b')
		`, jobA, tenantA, userA2, jobB, tenantB, userB1)
		if err != nil {
			t.Fatalf("seed transcript_jobs: %v", err)
		}

		// 1. transcript_jobs is strictly isolated by RLS without WHERE tenant_id.
		var gotJobs []uuid.UUID
		err = db.WithTenantTx(ctx, appPool, tenantA, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `SELECT id FROM transcript_jobs`)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var id uuid.UUID
				if err := rows.Scan(&id); err != nil {
					return err
				}
				gotJobs = append(gotJobs, id)
			}
			return rows.Err()
		})
		if err != nil {
			t.Fatalf("WithTenantTx(A) transcript_jobs: %v", err)
		}
		if len(gotJobs) != 1 || gotJobs[0] != jobA {
			t.Fatalf("expected only transcript job %s for tenant A, got %v", jobA, gotJobs)
		}

		// 2. siakad_app_user can INSERT into audit_logs inside WithTenantTx, and Tenant B cannot see it.
		err = db.WithTenantTx(ctx, appPool, tenantA, func(tx pgx.Tx) error {
			_, execErr := tx.Exec(ctx, `
				INSERT INTO audit_logs (id, tenant_id, actor_id, entity_type, entity_id, action, before_state, after_state)
				VALUES ($1, $2, $3, 'grade', $4, 'GRADE_LOCKED_ACADEMIC', '{"status":"APPROVED_PRODI"}'::jsonb, '{"status":"LOCKED_ACADEMIC"}'::jsonb)
			`, auditA, tenantA, userA1, jobA)
			return execErr
		})
		if err != nil {
			t.Fatalf("app insert audit_logs: %v", err)
		}

		var tenantBAuditCount int
		err = db.WithTenantTx(ctx, appPool, tenantB, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT count(*) FROM audit_logs`).Scan(&tenantBAuditCount)
		})
		if err != nil {
			t.Fatalf("tenant B query audit_logs: %v", err)
		}
		if tenantBAuditCount != 0 {
			t.Fatalf("expected 0 audit_logs for tenant B, got %d", tenantBAuditCount)
		}

		// 3. siakad_app_user must be denied UPDATE and DELETE on audit_logs (GRANT SELECT, INSERT only).
		err = db.WithTenantTx(ctx, appPool, tenantA, func(tx pgx.Tx) error {
			_, execErr := tx.Exec(ctx, `UPDATE audit_logs SET action = 'TAMPERED' WHERE id = $1`, auditA)
			return execErr
		})
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Fatalf("expected SQLSTATE 42501 on app UPDATE audit_logs, got: %v", err)
		}

		err = db.WithTenantTx(ctx, appPool, tenantA, func(tx pgx.Tx) error {
			_, execErr := tx.Exec(ctx, `DELETE FROM audit_logs WHERE id = $1`, auditA)
			return execErr
		})
		pgErr = nil
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Fatalf("expected SQLSTATE 42501 on app DELETE audit_logs, got: %v", err)
		}

		// 4. Even superuser UPDATE/DELETE on audit_logs is blocked by prevent_append_only_mutation() trigger.
		tx, err := adminPool.Begin(ctx)
		if err != nil {
			t.Fatalf("admin begin tx for audit_logs: %v", err)
		}
		defer func() { _ = tx.Rollback(ctx) }()

		if _, err := tx.Exec(ctx, `SAVEPOINT before_audit_update`); err != nil {
			t.Fatalf("savepoint: %v", err)
		}
		_, err = tx.Exec(ctx, `UPDATE audit_logs SET action = 'ADMIN_TAMPER' WHERE id = $1`, auditA)
		pgErr = nil
		if !errors.As(err, &pgErr) || pgErr.Code != "55000" {
			t.Fatalf("expected trigger SQLSTATE 55000 on admin UPDATE audit_logs, got: %v", err)
		}
		if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT before_audit_update`); err != nil {
			t.Fatalf("rollback savepoint: %v", err)
		}

		_, err = tx.Exec(ctx, `DELETE FROM audit_logs WHERE id = $1`, auditA)
		pgErr = nil
		if !errors.As(err, &pgErr) || pgErr.Code != "55000" {
			t.Fatalf("expected trigger SQLSTATE 55000 on admin DELETE audit_logs, got: %v", err)
		}

		// 5. Public verification SECURITY DEFINER function resolves public metadata without JWT/tenant context.
		var pubTenantCode, pubKey, pubStatus string
		if err := appPool.QueryRow(ctx, `
			SELECT tenant_code, public_key_ed25519, status
			FROM get_public_transcript_verification($1)
		`, jobA).Scan(&pubTenantCode, &pubKey, &pubStatus); err != nil {
			t.Fatalf("get_public_transcript_verification failed: %v", err)
		}
		if pubTenantCode != codeA || pubKey != "pub-a" || pubStatus != "COMPLETED" {
			t.Fatalf("unexpected public verification tuple: (%q, %q, %q)", pubTenantCode, pubKey, pubStatus)
		}
	})

	t.Run("nil tenant ID is rejected", func(t *testing.T) {
		err := db.WithTenantTx(ctx, appPool, uuid.Nil, func(tx pgx.Tx) error {
			return nil
		})
		if !errors.Is(err, db.ErrInvalidTenantID) {
			t.Fatalf("expected ErrInvalidTenantID, got %v", err)
		}
	})
}
