CREATE TABLE academic_terms (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    code VARCHAR(30) NOT NULL,
    name VARCHAR(100) NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, code)
);

CREATE INDEX idx_academic_terms_tenant ON academic_terms (tenant_id);

-- Enforce at most one active academic term per tenant.
CREATE UNIQUE INDEX idx_academic_terms_single_active
    ON academic_terms (tenant_id)
    WHERE is_active = TRUE;

ALTER TABLE academic_terms ENABLE ROW LEVEL SECURITY;
ALTER TABLE academic_terms FORCE ROW LEVEL SECURITY;
CREATE POLICY academic_terms_tenant_isolation ON academic_terms
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid);

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'siakad_app_user') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE academic_terms TO siakad_app_user;
    END IF;
END
$$;

-- Add student academic attributes for canonical transcripts (NIM), curriculum versioning, and IPS-based SKS limits.
ALTER TABLE users
    ADD COLUMN nim VARCHAR(30),
    ADD COLUMN curriculum_version_id UUID REFERENCES curriculum_versions(id) ON DELETE SET NULL,
    ADD COLUMN last_ips NUMERIC(3,2) CHECK (last_ips IS NULL OR (last_ips >= 0.00 AND last_ips <= 4.00));

CREATE UNIQUE INDEX idx_users_tenant_nim
    ON users (tenant_id, nim)
    WHERE nim IS NOT NULL;

-- Replace full unique constraint with a partial unique index so students can re-enroll in a DROPPED section.
ALTER TABLE enrollments
    DROP CONSTRAINT IF EXISTS enrollments_tenant_id_student_id_class_section_id_key;

CREATE UNIQUE INDEX idx_enrollments_active_student_section
    ON enrollments (tenant_id, student_id, class_section_id)
    WHERE status <> 'DROPPED';
