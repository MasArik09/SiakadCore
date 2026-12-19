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
