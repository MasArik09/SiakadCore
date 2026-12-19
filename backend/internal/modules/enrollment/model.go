package enrollment

import (
	"time"

	"github.com/google/uuid"
)

type SubmitKRSRequest struct {
	TermID          uuid.UUID   `json:"term_id"`
	ClassSectionIDs []uuid.UUID `json:"class_section_ids"`
}

type ApproveKRSRequest struct {
	Status string `json:"status"` // APPROVED (default) or DROPPED
}

type Enrollment struct {
	ID             uuid.UUID `json:"id"`
	TenantID       uuid.UUID `json:"tenant_id"`
	StudentID      uuid.UUID `json:"student_id"`
	StudentName    string    `json:"student_name,omitempty"`
	StudentEmail   string    `json:"student_email,omitempty"`
	ClassSectionID uuid.UUID `json:"class_section_id"`
	TermID         uuid.UUID `json:"term_id"`
	CourseID       uuid.UUID `json:"course_id"`
	CourseCode     string    `json:"course_code"`
	CourseName     string    `json:"course_name"`
	Credits        int       `json:"credits"`
	SectionCode    string    `json:"section_code"`
	DayOfWeek      int16     `json:"day_of_week"`
	StartTime      string    `json:"start_time"`
	EndTime        string    `json:"end_time"`
	LecturerName   string    `json:"lecturer_name,omitempty"`
	Status         string    `json:"status"`
	CreatedAt      time.Time `json:"created_at"`
}

type CompletedCourse struct {
	CourseID   uuid.UUID `json:"course_id"`
	CourseCode string    `json:"course_code"`
	CourseName string    `json:"course_name"`
	Credits    int       `json:"credits"`
	GradePoint float64   `json:"grade_point"`
}
