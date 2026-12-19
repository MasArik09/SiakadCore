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
  nim?: string | null;
  curriculum_version_id?: string | null;
  last_ips?: number | null;
  created_at: string;
}

export interface AcademicTerm {
  id: string;
  tenant_id: string;
  code: string;
  name: string;
  is_active: boolean;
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
    total_count?: number;
    tenant_id: string;
    tenant_code: string;
    rls_enforced: boolean;
    isolation_layer: string;
    query_note: string;
  };
}

export interface CurriculumVersion {
  id: string;
  tenant_id: string;
  program_study_id: string;
  name: string;
  is_active: boolean;
  created_at: string;
}

export interface Course {
  id: string;
  tenant_id: string;
  curriculum_version_id: string;
  code: string;
  name: string;
  credits: number;
  created_at: string;
}

export interface Prerequisite {
  course_id: string;
  course_code: string;
  course_name: string;
  prerequisite_course_id: string;
  prerequisite_code: string;
  prerequisite_name: string;
  min_grade_point: number;
}

export interface ClassSection {
  id: string;
  tenant_id: string;
  term_id: string;
  course_id: string;
  curriculum_version_id: string;
  course_code: string;
  course_name: string;
  credits: number;
  lecturer_id: string;
  lecturer_name: string;
  section_code: string;
  day_of_week: number;
  start_time: string;
  end_time: string;
  quota: number;
  enrolled_count: number;
  remaining_quota: number;
  prerequisites: string[];
}

export type EnrollmentStatus = "PENDING_APPROVAL" | "APPROVED" | "DROPPED";

export interface Enrollment {
  id: string;
  tenant_id: string;
  student_id: string;
  student_name?: string;
  student_email?: string;
  class_section_id: string;
  term_id: string;
  course_id: string;
  course_code: string;
  course_name: string;
  credits: number;
  section_code: string;
  day_of_week: number;
  start_time: string;
  end_time: string;
  lecturer_name?: string;
  status: EnrollmentStatus;
  created_at: string;
}

export interface MyEnrollmentsResponse {
  data: Enrollment[];
  meta: {
    count: number;
    total_credits: number;
    max_credits: number;
    last_ips?: number | null;
  };
}

export interface CompletedCourse {
  course_id: string;
  course_code: string;
  course_name: string;
  credits: number;
  grade_point: number;
}

export type InvoiceStatus =
  | "UNPAID"
  | "PAID"
  | "EXPIRED"
  | "LATE_PAYMENT_REVIEW"
  | "CANCELLED";

export type LedgerEntryType = "DEBIT" | "CREDIT" | "REVERSAL";

export interface Invoice {
  id: string;
  tenant_id: string;
  student_id: string;
  student_name?: string;
  student_email?: string;
  student_nim?: string | null;
  term_id: string;
  term_code?: string;
  term_name?: string;
  total_amount: number;
  status: InvoiceStatus;
  provider_va_number: string;
  provider_payment_id?: string | null;
  checkout_url?: string | null;
  expires_at: string;
  version: number;
  created_at: string;
  total_debit: number;
  total_credit: number;
  total_reversal: number;
  balance_due: number;
}

export interface LedgerEntry {
  id: string;
  tenant_id: string;
  invoice_id: string;
  student_id: string;
  entry_type: LedgerEntryType;
  amount: number;
  provider_tx_id?: string | null;
  description: string;
  created_at: string;
}

export interface MyInvoicesResponse {
  data: Invoice[];
  ledger: LedgerEntry[];
  meta: {
    count: number;
    ledger_count: number;
    provider?: string;
  };
}

export type SimulatorAction =
  | "PAY_SUCCESS"
  | "DUPLICATE_WEBHOOK_5X"
  | "PAY_AFTER_EXPIRED"
  | "INVALID_SIGNATURE"
  | "RESET_UNPAID";

export interface SimulatorAttempt {
  attempt: number;
  http_status: number;
  idempotent: boolean;
  invoice_status?: string;
  detail: string;
}

export interface SimulatorActionResult {
  action: SimulatorAction;
  summary: string;
  provider_tx_id?: string;
  credit_entries_count: number;
  invoice?: Invoice;
  attempts?: SimulatorAttempt[];
  signature_preview?: string;
}

export type GradeStatus =
  | "DRAFT"
  | "SUBMITTED"
  | "APPROVED_PRODI"
  | "LOCKED_ACADEMIC"
  | "GRADE_REVISION_REQUEST";

export interface Grade {
  id: string;
  tenant_id: string;
  enrollment_id: string;
  student_id: string;
  student_name: string;
  student_nim?: string | null;
  student_email: string;
  class_section_id: string;
  section_code: string;
  term_id: string;
  term_code: string;
  term_name: string;
  course_id: string;
  course_code: string;
  course_name: string;
  credits: number;
  program_study_id: string;
  lecturer_id: string;
  lecturer_name: string;
  numeric_score: number | null;
  letter_grade: string | null;
  grade_point: number | null;
  status: GradeStatus;
  revision_reason: string;
  created_at: string;
  updated_at: string;
}

export interface AuditLog {
  id: string;
  tenant_id: string;
  actor_id: string;
  actor_name: string;
  actor_email: string;
  actor_role: UserRole;
  entity_type: string;
  entity_id: string;
  action: string;
  before_state?: Record<string, unknown> | null;
  after_state?: Record<string, unknown> | null;
  ip_address?: string | null;
  created_at: string;
}

export interface CanonicalCourseGrade {
  course_code: string;
  course_name: string;
  credits: number;
  letter_grade: string;
  grade_point: number;
}

export interface CanonicalTranscript {
  tenant_code: string;
  tenant_name: string;
  nim: string;
  student_name: string;
  total_credits: number;
  gpa: number;
  courses: CanonicalCourseGrade[];
}

export type TranscriptJobStatus = "PROCESSING" | "COMPLETED" | "FAILED";

export interface TranscriptJob {
  id: string;
  tenant_id: string;
  student_id: string;
  student_name?: string;
  student_nim?: string | null;
  status: TranscriptJobStatus;
  canonical_payload?: CanonicalTranscript | null;
  payload_hash?: string | null;
  signature_ed25519?: string | null;
  has_pdf: boolean;
  verify_url?: string;
  error_message?: string;
  created_at: string;
  completed_at?: string | null;
}

export type VerificationStatus =
  | "VALID"
  | "TAMPERED_OR_OUTDATED"
  | "INVALID_SIGNATURE"
  | "PENDING";

export interface PublicVerificationResult {
  job_id: string;
  tenant_code: string;
  tenant_name: string;
  public_key_ed25519: string;
  job_status: string;
  verification_status: VerificationStatus;
  signature_valid: boolean;
  live_integrity_match: boolean;
  message: string;
  snapshot_payload_hash: string;
  live_payload_hash?: string;
  signature_used: string;
  canonical_payload?: CanonicalTranscript | null;
  live_payload?: CanonicalTranscript | null;
  issued_at?: string | null;
  verified_at: string;
}
