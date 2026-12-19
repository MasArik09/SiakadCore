CREATE TABLE invoices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    student_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    term_id UUID NOT NULL REFERENCES academic_terms(id) ON DELETE RESTRICT,
    total_amount BIGINT NOT NULL CHECK (total_amount > 0),
    status VARCHAR(30) NOT NULL DEFAULT 'UNPAID'
        CHECK (status IN ('UNPAID', 'PAID', 'EXPIRED', 'LATE_PAYMENT_REVIEW', 'CANCELLED')),
    provider_va_number VARCHAR(100),
    expires_at TIMESTAMPTZ NOT NULL,
    version INT NOT NULL DEFAULT 1 CHECK (version >= 1),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Enforce one active (non-cancelled) tuition invoice per student per academic term.
CREATE UNIQUE INDEX idx_invoices_active_student_term
    ON invoices (tenant_id, student_id, term_id)
    WHERE status <> 'CANCELLED';

CREATE INDEX idx_invoices_tenant_student_term ON invoices (tenant_id, student_id, term_id);
CREATE INDEX idx_invoices_expiry_scan ON invoices (tenant_id, status, expires_at) WHERE status = 'UNPAID';

CREATE TABLE ledger_entries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    invoice_id UUID NOT NULL REFERENCES invoices(id) ON DELETE RESTRICT,
    student_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    entry_type VARCHAR(20) NOT NULL CHECK (entry_type IN ('DEBIT', 'CREDIT', 'REVERSAL')),
    amount BIGINT NOT NULL CHECK (amount > 0),
    provider_tx_id VARCHAR(120),
    description TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Prevent double-crediting when identical webhooks arrive concurrently or repeatedly.
CREATE UNIQUE INDEX idx_ledger_idempotency
    ON ledger_entries (tenant_id, provider_tx_id)
    WHERE provider_tx_id IS NOT NULL;

CREATE INDEX idx_ledger_entries_tenant_invoice ON ledger_entries (tenant_id, invoice_id, created_at);
CREATE INDEX idx_ledger_entries_tenant_student ON ledger_entries (tenant_id, student_id, created_at DESC);

-- Database-level immutability trigger for append-only financial ledger (and reusable for audit_logs in Fase 4).
CREATE OR REPLACE FUNCTION prevent_append_only_mutation()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    RAISE EXCEPTION 'table % is immutable append-only: % operations are forbidden', TG_TABLE_NAME, TG_OP
        USING ERRCODE = '55000';
END;
$$;

CREATE TRIGGER trg_ledger_entries_immutable
    BEFORE UPDATE OR DELETE ON ledger_entries
    FOR EACH ROW
    EXECUTE FUNCTION prevent_append_only_mutation();

-- Enforce PostgreSQL Row-Level Security on both billing tables.
ALTER TABLE invoices ENABLE ROW LEVEL SECURITY;
ALTER TABLE invoices FORCE ROW LEVEL SECURITY;
CREATE POLICY invoices_tenant_isolation ON invoices
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid);

ALTER TABLE ledger_entries ENABLE ROW LEVEL SECURITY;
ALTER TABLE ledger_entries FORCE ROW LEVEL SECURITY;
CREATE POLICY ledger_entries_tenant_isolation ON ledger_entries
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid);

-- Defense-in-depth: explicitly REVOKE UPDATE/DELETE/TRUNCATE (granted by schema default privileges)
-- so siakad_app_user ONLY has SELECT and INSERT on ledger_entries.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'siakad_app_user') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE invoices TO siakad_app_user;
        REVOKE UPDATE, DELETE, TRUNCATE ON TABLE ledger_entries FROM siakad_app_user;
        GRANT SELECT, INSERT ON TABLE ledger_entries TO siakad_app_user;
    END IF;
END
$$;
