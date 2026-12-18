export interface TenantPublic {
  id: string;
  code: string;
  name: string;
  is_active: boolean;
}

export interface TenantDetail extends TenantPublic {
  public_key_ed25519: string;
  created_at: string;
}

export type UserRole =
  | "super_admin"
  | "admin_kampus"
  | "admin_prodi"
  | "dosen"
  | "mahasiswa";

export interface User {
  id: string;
  tenant_id: string;
  email: string;
  full_name: string;
  role: UserRole;
  program_study_id?: string | null;
  advisor_id?: string | null;
  created_at: string;
}

export interface TokenPair {
  access_token: string;
  refresh_token: string;
  token_type: string;
  expires_in: number;
}

export interface AuthSession {
  tokens: TokenPair;
  user: User;
  tenant: TenantPublic;
}

export interface DemoTenantGroup {
  tenant: TenantPublic;
  users: User[];
}

export interface UsersListResponse {
  data: User[];
  meta: {
    count: number;
    tenant_id: string;
    tenant_code: string;
    rls_enforced: boolean;
    isolation_layer: string;
    query_note: string;
  };
}
