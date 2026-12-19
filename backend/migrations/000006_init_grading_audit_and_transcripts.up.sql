CREATE TABLE grades (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    enrollment_id UUID UNIQUE NOT NULL REFERENCES enrollments(id) ON DELETE CASCADE,
    numeric_score NUMERIC(5,2) CHECK (numeric_score IS NULL OR (numeric_score >= 0 AND numeric_score <= 100)),
    letter_grade VARCHAR(5),
    grade_point NUMERIC(3,2) CHECK (grade_point IS NULL OR (grade_point >= 0 AND grade_point <= 4.00)),
    status VARCHAR(30) NOT NULL DEFAULT 'DRAFT'
        CHECK (status IN ('DRAFT', 'SUBMITTED', 'APPROVED_PRODI', 'LOCKED_ACADEMIC', 'GRADE_REVISION_REQUEST')),
    revision_reason TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_grades_tenant_status ON grades (tenant_id, status);
CREATE INDEX idx_grades_tenant_enrollment ON grades (tenant_id, enrollment_id);

CREATE TABLE audit_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    actor_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    entity_type VARCHAR(50) NOT NULL,
    entity_id UUID NOT NULL,
    action VARCHAR(50) NOT NULL,
    before_state JSONB,
    after_state JSONB,
    ip_address INET,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_audit_logs_tenant_created ON audit_logs (tenant_id, created_at DESC);
CREATE INDEX idx_audit_logs_tenant_entity ON audit_logs (tenant_id, entity_type, entity_id, created_at DESC);

-- Reuse prevent_append_only_mutation() trigger from migration 000004 for defense-in-depth immutability.
CREATE TRIGGER trg_audit_logs_immutable
    BEFORE UPDATE OR DELETE ON audit_logs
    FOR EACH ROW
    EXECUTE FUNCTION prevent_append_only_mutation();

CREATE TABLE transcript_jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    student_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status VARCHAR(20) NOT NULL DEFAULT 'PROCESSING'
        CHECK (status IN ('PROCESSING', 'COMPLETED', 'FAILED')),
    canonical_payload JSONB,
    payload_hash VARCHAR(64),
    signature_ed25519 TEXT,
    file_path TEXT,
    error_message TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ
);

CREATE INDEX idx_transcript_jobs_tenant_student ON transcript_jobs (tenant_id, student_id, created_at DESC);

-- Enforce PostgreSQL Row-Level Security on all Fase 4 tables.
ALTER TABLE grades ENABLE ROW LEVEL SECURITY;
ALTER TABLE grades FORCE ROW LEVEL SECURITY;
CREATE POLICY grades_tenant_isolation ON grades
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid);

ALTER TABLE audit_logs ENABLE ROW LEVEL SECURITY;
ALTER TABLE audit_logs FORCE ROW LEVEL SECURITY;
CREATE POLICY audit_logs_tenant_isolation ON audit_logs
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid);

ALTER TABLE transcript_jobs ENABLE ROW LEVEL SECURITY;
ALTER TABLE transcript_jobs FORCE ROW LEVEL SECURITY;
CREATE POLICY transcript_jobs_tenant_isolation ON transcript_jobs
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid);

-- Narrow SECURITY DEFINER function for public transcript verification without JWT.
-- Intentionally returns ONLY public metadata and signed snapshot (never encrypted_private_key).
CREATE OR REPLACE FUNCTION get_public_transcript_verification(p_job_id UUID)
RETURNS TABLE (
    job_id UUID,
    tenant_id UUID,
    tenant_code VARCHAR(50),
    tenant_name VARCHAR(255),
    public_key_ed25519 TEXT,
    student_id UUID,
    status VARCHAR(20),
    canonical_payload JSONB,
    payload_hash VARCHAR(64),
    signature_ed25519 TEXT,
    created_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ
)
LANGUAGE sql
SECURITY DEFINER
SET search_path = public, pg_temp
AS $$
    SELECT
        j.id AS job_id,
        j.tenant_id,
        t.code AS tenant_code,
        t.name AS tenant_name,
        t.public_key_ed25519,
        j.student_id,
        j.status,
        j.canonical_payload,
        j.payload_hash,
        j.signature_ed25519,
        j.created_at,
        j.completed_at
    FROM public.transcript_jobs j
    JOIN public.tenants t ON t.id = j.tenant_id
    WHERE j.id = p_job_id
    LIMIT 1;
$$;

-- Defense-in-depth privileges for non-superuser siakad_app_user:
-- audit_logs is strictly append-only (SELECT, INSERT only).
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'siakad_app_user') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE grades, transcript_jobs TO siakad_app_user;
        REVOKE UPDATE, DELETE, TRUNCATE ON TABLE audit_logs FROM siakad_app_user;
        GRANT SELECT, INSERT ON TABLE audit_logs TO siakad_app_user;
        GRANT EXECUTE ON FUNCTION get_public_transcript_verification(UUID) TO siakad_app_user;
    END IF;
END
$$;
