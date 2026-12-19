package academic

import (
	"time"

	"github.com/google/uuid"
)

type AcademicTerm struct {
	ID        uuid.UUID `json:"id"`
	TenantID  uuid.UUID `json:"tenant_id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
}

type CurriculumVersion struct {
	ID             uuid.UUID `json:"id"`
	TenantID       uuid.UUID `json:"tenant_id"`
	ProgramStudyID uuid.UUID `json:"program_study_id"`
	Name           string    `json:"name"`
	IsActive       bool      `json:"is_active"`
	CreatedAt      time.Time `json:"created_at"`
}

type Course struct {
	ID                  uuid.UUID `json:"id"`
	TenantID            uuid.UUID `json:"tenant_id"`
	CurriculumVersionID uuid.UUID `json:"curriculum_version_id"`
	Code                string    `json:"code"`
	Name                string    `json:"name"`
	Credits             int       `json:"credits"`
	CreatedAt           time.Time `json:"created_at"`
}

type Prerequisite struct {
	CourseID             uuid.UUID `json:"course_id"`
	CourseCode           string    `json:"course_code"`
	CourseName           string    `json:"course_name"`
	PrerequisiteCourseID uuid.UUID `json:"prerequisite_course_id"`
	PrerequisiteCode     string    `json:"prerequisite_code"`
	PrerequisiteName     string    `json:"prerequisite_name"`
	MinGradePoint        float64   `json:"min_grade_point"`
}

type ClassSection struct {
	ID                  uuid.UUID `json:"id"`
	TenantID            uuid.UUID `json:"tenant_id"`
	TermID              uuid.UUID `json:"term_id"`
	CourseID            uuid.UUID `json:"course_id"`
	CurriculumVersionID uuid.UUID `json:"curriculum_version_id"`
	CourseCode          string    `json:"course_code"`
	CourseName          string    `json:"course_name"`
	Credits             int       `json:"credits"`
	LecturerID          uuid.UUID `json:"lecturer_id"`
	LecturerName        string    `json:"lecturer_name"`
	SectionCode         string    `json:"section_code"`
	DayOfWeek           int16     `json:"day_of_week"`
	StartTime           string    `json:"start_time"`
	EndTime             string    `json:"end_time"`
	Quota               int       `json:"quota"`
	EnrolledCount       int       `json:"enrolled_count"`
	RemainingQuota      int       `json:"remaining_quota"`
	Prerequisites       []string  `json:"prerequisites"`
}

type CreateCurriculumRequest struct {
	ProgramStudyID uuid.UUID `json:"program_study_id"`
	Name           string    `json:"name"`
	IsActive       *bool     `json:"is_active"`
}

type CreateCourseRequest struct {
	CurriculumVersionID uuid.UUID `json:"curriculum_version_id"`
	Code                string    `json:"code"`
	Name                string    `json:"name"`
	Credits             int       `json:"credits"`
}

type AddPrerequisiteRequest struct {
	CourseID             uuid.UUID `json:"course_id"`
	PrerequisiteCourseID uuid.UUID `json:"prerequisite_course_id"`
	MinGradePoint        *float64  `json:"min_grade_point"`
}

type CreateClassSectionRequest struct {
	TermID      uuid.UUID `json:"term_id"`
	CourseID    uuid.UUID `json:"course_id"`
	LecturerID  uuid.UUID `json:"lecturer_id"`
	SectionCode string    `json:"section_code"`
	DayOfWeek   int16     `json:"day_of_week"`
	StartTime   string    `json:"start_time"` // "HH:MM"
	EndTime     string    `json:"end_time"`   // "HH:MM"
	Quota       int       `json:"quota"`
}
