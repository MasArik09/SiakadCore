DROP FUNCTION IF EXISTS list_active_tenants();
DROP FUNCTION IF EXISTS lookup_tenant_by_code(VARCHAR);

DROP POLICY IF EXISTS users_tenant_isolation_policy ON users;
DROP POLICY IF EXISTS tenants_isolation_policy ON tenants;

DROP TABLE IF EXISTS users;
DROP TABLE IF EXISTS tenants;
