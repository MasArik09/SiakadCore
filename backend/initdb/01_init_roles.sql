-- Creates the non-superuser application role used by API & Worker.
-- PostgreSQL Row-Level Security (RLS) is ALWAYS enforced for this role
-- because it has NOSUPERUSER and NOBYPASSRLS.

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'siakad_app_user') THEN
        CREATE ROLE siakad_app_user
            WITH LOGIN
            PASSWORD 'siakad_app_secret'
            NOSUPERUSER
            NOCREATEDB
            NOCREATEROLE
            NOINHERIT
            NOBYPASSRLS;
    END IF;
END
$$;

GRANT CONNECT ON DATABASE siakadcore TO siakad_app_user;
GRANT USAGE ON SCHEMA public TO siakad_app_user;

ALTER DEFAULT PRIVILEGES IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO siakad_app_user;

ALTER DEFAULT PRIVILEGES IN SCHEMA public
    GRANT USAGE, SELECT ON SEQUENCES TO siakad_app_user;
