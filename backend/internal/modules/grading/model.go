package grading

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

const (
	StatusDraft                = "DRAFT"
	StatusSubmitted            = "SUBMITTED"
	StatusApprovedProdi        = "APPROVED_PRODI"
	StatusLockedAcademic       = "LOCKED_ACADEMIC"
	StatusGradeRevisionRequest = "GRADE_REVISION_REQUEST"

	TranscriptStatusProcessing = "PROCESSING"
	TranscriptStatusCompleted  = "COMPLETED"
	TranscriptStatusFailed     = "FAILED"

	TaskTypeGenerateTranscript = "grading:generate_transcript"
)

type Grade struct {
	ID             uuid.UUID  `json:"id"`
	TenantID       uuid.UUID  `json:"tenant_id"`
	EnrollmentID   uuid.UUID  `json:"enrollment_id"`
	StudentID      uuid.UUID  `json:"student_id"`
	StudentName    string     `json:"student_name"`
	StudentNIM     *string    `json:"student_nim,omitempty"`
	StudentEmail   string     `json:"student_email"`
	ClassSectionID uuid.UUID  `json:"class_section_id"`
	SectionCode    string     `json:"section_code"`
	TermID         uuid.UUID  `json:"term_id"`
	TermCode       string     `json:"term_code"`
	TermName       string     `json:"term_name"`
	CourseID       uuid.UUID  `json:"course_id"`
	CourseCode     string     `json:"course_code"`
	CourseName     string     `json:"course_name"`
	Credits        int        `json:"credits"`
	ProgramStudyID uuid.UUID  `json:"program_study_id"`
	LecturerID     uuid.UUID  `json:"lecturer_id"`
	LecturerName   string     `json:"lecturer_name"`
	NumericScore   *float64   `json:"numeric_score"`
	LetterGrade    *string    `json:"letter_grade"`
	GradePoint     *float64   `json:"grade_point"`
	Status         string     `json:"status"`
	RevisionReason string     `json:"revision_reason"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

type TransitionGradeRequest struct {
	TargetStatus   string   `json:"target_status"`
	NumericScore   *float64 `json:"numeric_score"`
	RevisionReason string   `json:"revision_reason"`
}

type AuditLog struct {
	ID          uuid.UUID       `json:"id"`
	TenantID    uuid.UUID       `json:"tenant_id"`
	ActorID     uuid.UUID       `json:"actor_id"`
	ActorName   string          `json:"actor_name"`
	ActorEmail  string          `json:"actor_email"`
	ActorRole   string          `json:"actor_role"`
	EntityType  string          `json:"entity_type"`
	EntityID    uuid.UUID       `json:"entity_id"`
	Action      string          `json:"action"`
	BeforeState json.RawMessage `json:"before_state"`
	AfterState  json.RawMessage `json:"after_state"`
	IPAddress   *string         `json:"ip_address,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
}

type CanonicalCourseGrade struct {
	CourseCode  string  `json:"course_code"`
	CourseName  string  `json:"course_name"`
	Credits     int     `json:"credits"`
	LetterGrade string  `json:"letter_grade"`
	GradePoint  float64 `json:"grade_point"`
}

type CanonicalTranscript struct {
	TenantCode   string                 `json:"tenant_code"`
	TenantName   string                 `json:"tenant_name"`
	NIM          string                 `json:"nim"`
	StudentName  string                 `json:"student_name"`
	TotalCredits int                    `json:"total_credits"`
	GPA          float64                `json:"gpa"`
	Courses      []CanonicalCourseGrade `json:"courses"`
}

type TranscriptJob struct {
	ID               uuid.UUID            `json:"id"`
	TenantID         uuid.UUID            `json:"tenant_id"`
	StudentID        uuid.UUID            `json:"student_id"`
	StudentName      string               `json:"student_name,omitempty"`
	StudentNIM       *string              `json:"student_nim,omitempty"`
	Status           string               `json:"status"`
	CanonicalPayload *CanonicalTranscript `json:"canonical_payload,omitempty"`
	PayloadHash      *string              `json:"payload_hash,omitempty"`
	SignatureEd25519 *string              `json:"signature_ed25519,omitempty"`
	FilePath         *string              `json:"-"`
	HasPDF           bool                 `json:"has_pdf"`
	VerifyURL        string               `json:"verify_url,omitempty"`
	ErrorMessage     string               `json:"error_message,omitempty"`
	CreatedAt        time.Time            `json:"created_at"`
	CompletedAt      *time.Time           `json:"completed_at,omitempty"`
}

type GenerateTranscriptTaskPayload struct {
	TenantID  uuid.UUID `json:"tenant_id"`
	JobID     uuid.UUID `json:"job_id"`
	StudentID uuid.UUID `json:"student_id"`
}

type PublicVerificationResult struct {
	JobID               uuid.UUID            `json:"job_id"`
	TenantCode          string               `json:"tenant_code"`
	TenantName          string               `json:"tenant_name"`
	PublicKeyEd25519    string               `json:"public_key_ed25519"`
	JobStatus           string               `json:"job_status"`
	VerificationStatus  string               `json:"verification_status"` // VALID | TAMPERED_OR_OUTDATED | INVALID_SIGNATURE | PENDING
	SignatureValid      bool                 `json:"signature_valid"`
	LiveIntegrityMatch  bool                 `json:"live_integrity_match"`
	Message             string               `json:"message"`
	SnapshotPayloadHash string               `json:"snapshot_payload_hash"`
	LivePayloadHash     string               `json:"live_payload_hash,omitempty"`
	SignatureUsed       string               `json:"signature_used"`
	CanonicalPayload    *CanonicalTranscript `json:"canonical_payload,omitempty"`
	LivePayload         *CanonicalTranscript `json:"live_payload,omitempty"`
	IssuedAt            *time.Time           `json:"issued_at,omitempty"`
	VerifiedAt          time.Time            `json:"verified_at"`
}
