import type {
  AuthSession,
  DemoTenantGroup,
  TenantDetail,
  UsersListResponse,
} from "./types";

const API_BASE =
  process.env.NEXT_PUBLIC_API_URL?.replace(/\/$/, "") || "http://localhost:8080";

export class ApiError extends Error {
  status: number;
  constructor(message: string, status: number) {
    super(message);
    this.status = status;
  }
}

async function request<T>(
  path: string,
  options: RequestInit = {},
  session?: AuthSession | null
): Promise<T> {
  const headers = new Headers(options.headers);
  headers.set("Content-Type", "application/json");
  if (session) {
    headers.set("Authorization", `Bearer ${session.tokens.access_token}`);
    headers.set("X-Tenant-Code", session.tenant.code);
  }

  const res = await fetch(`${API_BASE}${path}`, {
    ...options,
    headers,
    cache: "no-store",
  });

  const payload = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new ApiError(
      payload?.error || `Request failed with status ${res.status}`,
      res.status
    );
  }
  return payload as T;
}

export async function login(input: {
  tenant_code: string;
  email: string;
  password: string;
}): Promise<AuthSession> {
  const res = await request<{ data: AuthSession }>("/api/v1/auth/login", {
    method: "POST",
    body: JSON.stringify(input),
  });
  return res.data;
}

export async function fetchDemoAccounts(): Promise<DemoTenantGroup[]> {
  const res = await request<{ data: DemoTenantGroup[] }>(
    "/api/v1/auth/demo-accounts"
  );
  return res.data;
}

export async function demoSwitch(input: {
  tenant_code: string;
  role?: string;
  email?: string;
}): Promise<AuthSession> {
  const res = await request<{ data: AuthSession }>("/api/v1/auth/demo-switch", {
    method: "POST",
    body: JSON.stringify(input),
  });
  return res.data;
}

export async function fetchCurrentTenant(
  session: AuthSession
): Promise<TenantDetail> {
  const res = await request<{ data: TenantDetail }>(
    "/api/v1/tenants/current",
    {},
    session
  );
  return res.data;
}

export async function fetchTenantUsers(
  session: AuthSession
): Promise<UsersListResponse> {
  return request<UsersListResponse>("/api/v1/users", {}, session);
}
