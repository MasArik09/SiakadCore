import type {
  AcademicTerm,
  AuditLog,
  AuthSession,
  ClassSection,
  CompletedCourse,
  Course,
  CurriculumVersion,
  DemoTenantGroup,
  Enrollment,
  Grade,
  GradeStatus,
  Invoice,
  LedgerEntry,
  MyEnrollmentsResponse,
  MyInvoicesResponse,
  Prerequisite,
  PublicVerificationResult,
  SimulatorAction,
  SimulatorActionResult,
  TenantDetail,
  TranscriptJob,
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

  if (res.status === 204) {
    return undefined as T;
  }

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

export async function fetchAcademicTerms(
  session: AuthSession
): Promise<AcademicTerm[]> {
  const res = await request<{ data: AcademicTerm[] }>(
    "/api/v1/terms",
    {},
    session
  );
  return res.data;
}

export async function fetchClasses(
  session: AuthSession
): Promise<ClassSection[]> {
  const res = await request<{ data: ClassSection[] }>(
    "/api/v1/classes",
    {},
    session
  );
  return res.data;
}

export async function fetchMyEnrollments(
  session: AuthSession
): Promise<MyEnrollmentsResponse> {
  return request<MyEnrollmentsResponse>("/api/v1/krs/my", {}, session);
}

export async function fetchCompletedCourses(
  session: AuthSession
): Promise<CompletedCourse[]> {
  const res = await request<{ data: CompletedCourse[] }>(
    "/api/v1/krs/completed",
    {},
    session
  );
  return res.data;
}

export async function submitKRS(
  session: AuthSession,
  input: { term_id?: string; class_section_ids: string[] }
): Promise<Enrollment[]> {
  const res = await request<{ data: Enrollment[] }>(
    "/api/v1/krs/submit",
    {
      method: "POST",
      body: JSON.stringify(input),
    },
    session
  );
  return res.data;
}

export async function fetchAdviseeEnrollments(
  session: AuthSession
): Promise<Enrollment[]> {
  const res = await request<{ data: Enrollment[] }>(
    "/api/v1/krs/advisees",
    {},
    session
  );
  return res.data;
}

export async function approveEnrollment(
  session: AuthSession,
  enrollmentId: string,
  status: "APPROVED" | "DROPPED"
): Promise<Enrollment> {
  const res = await request<{ data: Enrollment }>(
    `/api/v1/krs/${enrollmentId}/approve`,
    {
      method: "PATCH",
      body: JSON.stringify({ status }),
    },
    session
  );
  return res.data;
}

export async function fetchCurriculums(
  session: AuthSession
): Promise<CurriculumVersion[]> {
  const res = await request<{ data: CurriculumVersion[] }>(
    "/api/v1/curriculums",
    {},
    session
  );
  return res.data;
}

export async function fetchCourses(
  session: AuthSession,
  curriculumId?: string
): Promise<Course[]> {
  const qs = curriculumId
    ? `?curriculum_version_id=${encodeURIComponent(curriculumId)}`
    : "";
  const res = await request<{ data: Course[] }>(
    `/api/v1/courses${qs}`,
    {},
    session
  );
  return res.data;
}

export async function fetchPrerequisites(
  session: AuthSession,
  curriculumId: string
): Promise<Prerequisite[]> {
  const res = await request<{ data: Prerequisite[] }>(
    `/api/v1/curriculums/${curriculumId}/prerequisites`,
    {},
    session
  );
  return res.data;
}

export async function addPrerequisite(
  session: AuthSession,
  curriculumId: string,
  input: {
    course_id: string;
    prerequisite_course_id: string;
    min_grade_point: number;
  }
): Promise<Prerequisite> {
  const res = await request<{ data: Prerequisite }>(
    `/api/v1/curriculums/${curriculumId}/prerequisites`,
    {
      method: "POST",
      body: JSON.stringify(input),
    },
    session
  );
  return res.data;
}

export async function deletePrerequisite(
  session: AuthSession,
  curriculumId: string,
  courseId: string,
  prerequisiteCourseId: string
): Promise<void> {
  const qs = `?course_id=${encodeURIComponent(
    courseId
  )}&prerequisite_course_id=${encodeURIComponent(prerequisiteCourseId)}`;
  await request<void>(
    `/api/v1/curriculums/${curriculumId}/prerequisites${qs}`,
    {
      method: "DELETE",
    },
    session
  );
}

export async function fetchMyInvoices(
  session: AuthSession
): Promise<MyInvoicesResponse> {
  return request<MyInvoicesResponse>("/api/v1/invoices/my", {}, session);
}

export async function fetchTenantInvoices(
  session: AuthSession
): Promise<Invoice[]> {
  const res = await request<{ data: Invoice[] }>("/api/v1/invoices", {}, session);
  return res.data;
}

export async function fetchInvoiceLedger(
  session: AuthSession,
  invoiceId: string
): Promise<{ data: LedgerEntry[]; invoice: Invoice }> {
  return request<{ data: LedgerEntry[]; invoice: Invoice }>(
    `/api/v1/invoices/${invoiceId}/ledger`,
    {},
    session
  );
}

export async function createInvoice(
  session: AuthSession,
  input: { student_id: string; total_amount: number; description?: string }
): Promise<Invoice> {
  const res = await request<{ data: Invoice }>(
    "/api/v1/invoices",
    {
      method: "POST",
      body: JSON.stringify(input),
    },
    session
  );
  return res.data;
}

export async function runPaymentSimulator(
  session: AuthSession,
  input: { action: SimulatorAction; invoice_id?: string; amount?: number }
): Promise<SimulatorActionResult> {
  const res = await request<{ data: SimulatorActionResult }>(
    "/api/v1/simulator/payment-actions",
    {
      method: "POST",
      body: JSON.stringify(input),
    },
    session
  );
  return res.data;
}

export async function fetchGrades(session: AuthSession): Promise<Grade[]> {
  const res = await request<{ data: Grade[] }>("/api/v1/grades", {}, session);
  return res.data;
}

export async function transitionGrade(
  session: AuthSession,
  gradeId: string,
  input: {
    target_status: GradeStatus;
    numeric_score?: number;
    revision_reason?: string;
  }
): Promise<Grade> {
  const res = await request<{ data: Grade }>(
    `/api/v1/grades/${gradeId}/transition`,
    {
      method: "PATCH",
      body: JSON.stringify(input),
    },
    session
  );
  return res.data;
}

export async function fetchAuditLogs(
  session: AuthSession,
  entityType?: string
): Promise<AuditLog[]> {
  const qs = entityType
    ? `?entity_type=${encodeURIComponent(entityType)}`
    : "";
  const res = await request<{ data: AuditLog[] }>(
    `/api/v1/audit-logs${qs}`,
    {},
    session
  );
  return res.data;
}

export async function generateTranscript(
  session: AuthSession
): Promise<TranscriptJob> {
  const res = await request<{ data: TranscriptJob }>(
    "/api/v1/transcripts/generate",
    {
      method: "POST",
    },
    session
  );
  return res.data;
}

export async function fetchTranscripts(
  session: AuthSession
): Promise<TranscriptJob[]> {
  const res = await request<{ data: TranscriptJob[] }>(
    "/api/v1/transcripts",
    {},
    session
  );
  return res.data;
}

export async function downloadTranscriptPDF(
  session: AuthSession,
  jobId: string,
  suggestedName?: string
): Promise<void> {
  const res = await fetch(`${API_BASE}/api/v1/transcripts/${jobId}/download`, {
    method: "GET",
    headers: {
      Authorization: `Bearer ${session.tokens.access_token}`,
      "X-Tenant-Code": session.tenant.code,
    },
    cache: "no-store",
  });
  if (!res.ok) {
    const payload = await res.json().catch(() => ({}));
    throw new ApiError(
      payload?.error || `Gagal mengunduh PDF (status ${res.status})`,
      res.status
    );
  }
  const blob = await res.blob();
  const url = window.URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = suggestedName || `Transkrip-${jobId.slice(0, 8)}.pdf`;
  document.body.appendChild(a);
  a.click();
  a.remove();
  window.URL.revokeObjectURL(url);
}

export async function verifyPublicTranscript(
  jobId: string,
  sig?: string
): Promise<PublicVerificationResult> {
  const qs = sig ? `?sig=${encodeURIComponent(sig)}` : "";
  const res = await request<{ data: PublicVerificationResult }>(
    `/api/v1/verify/${encodeURIComponent(jobId)}${qs}`
  );
  return res.data;
}
