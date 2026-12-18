CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE tenants (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code VARCHAR(50) UNIQUE NOT NULL,
    name VARCHAR(255) NOT NULL,
    public_key_ed25519 TEXT NOT NULL,
    encrypted_private_key TEXT NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    email VARCHAR(255) NOT NULL,
    full_name VARCHAR(255) NOT NULL DEFAULT '',
    password_hash TEXT NOT NULL,
    role VARCHAR(30) NOT NULL CHECK (role IN ('super_admin', 'admin_kampus', 'admin_prodi', 'dosen', 'mahasiswa')),
    program_study_id UUID,
    advisor_id UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (tenant_id, email)
);

CREATE INDEX idx_users_tenant_id ON users (tenant_id);
CREATE INDEX idx_users_tenant_role ON users (tenant_id, role);

-- Enable and FORCE Row-Level Security on both tables.
-- NULLIF prevents empty-string UUID cast errors when app.current_tenant_id is unset.
ALTER TABLE tenants ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenants FORCE ROW LEVEL SECURITY;

CREATE POLICY tenants_isolation_policy ON tenants
    USING (id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid)
    WITH CHECK (id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid);

ALTER TABLE users ENABLE ROW LEVEL SECURITY;
ALTER TABLE users FORCE ROW LEVEL SECURITY;

CREATE POLICY users_tenant_isolation_policy ON users
    USING (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid)
    WITH CHECK (tenant_id = NULLIF(current_setting('app.current_tenant_id', true), '')::uuid);

-- Narrow SECURITY DEFINER helpers for pre-authentication tenant resolution.
-- They intentionally expose ONLY public metadata (never encrypted_private_key or users).
CREATE OR REPLACE FUNCTION lookup_tenant_by_code(p_code VARCHAR)
RETURNS TABLE (
    id UUID,
    code VARCHAR(50),
    name VARCHAR(255),
    is_active BOOLEAN
)
LANGUAGE sql
SECURITY DEFINER
SET search_path = public, pg_temp
AS $$
    SELECT t.id, t.code, t.name, t.is_active
    FROM public.tenants t
    WHERE lower(t.code) = lower(p_code)
    LIMIT 1;
$$;

CREATE OR REPLACE FUNCTION list_active_tenants()
RETURNS TABLE (
    id UUID,
    code VARCHAR(50),
    name VARCHAR(255),
    is_active BOOLEAN
)
LANGUAGE sql
SECURITY DEFINER
SET search_path = public, pg_temp
AS $$
    SELECT t.id, t.code, t.name, t.is_active
    FROM public.tenants t
    WHERE t.is_active = TRUE
    ORDER BY t.code ASC;
$$;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'siakad_app_user') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE tenants, users TO siakad_app_user;
        GRANT EXECUTE ON FUNCTION lookup_tenant_by_code(VARCHAR) TO siakad_app_user;
        GRANT EXECUTE ON FUNCTION list_active_tenants() TO siakad_app_user;
    END IF;
END
$$;
