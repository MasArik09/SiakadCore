package grading

import (
	"encoding/json"
	"errors"
	"math"
	"sort"
	"strings"
)

var (
	ErrGradeNotFound          = errors.New("grade record not found")
	ErrEnrollmentNotApproved  = errors.New("grades can only be recorded for APPROVED enrollments")
	ErrInvalidTransition      = errors.New("invalid grade status transition")
	ErrForbiddenRole          = errors.New("your role is not allowed to perform this grade transition")
	ErrForbiddenLecturer      = errors.New("forbidden: you are not the assigned lecturer for this class section")
	ErrForbiddenProdi         = errors.New("forbidden: course does not belong to your program study")
	ErrForbiddenTranscript    = errors.New("forbidden: you may only access your own transcripts")
	ErrScoreRequired          = errors.New("numeric_score is required before submitting a grade")
	ErrInvalidScore           = errors.New("numeric_score must be between 0 and 100")
	ErrRevisionReasonRequired = errors.New("revision_reason is required when requesting a post-lock grade revision")
	ErrNoLockedGrades         = errors.New("belum ada nilai berstatus LOCKED_ACADEMIC untuk dicetak ke transkrip")
	ErrTranscriptNotFound     = errors.New("transcript job not found")
	ErrTranscriptNotReady     = errors.New("transcript PDF is not ready yet")
)

// ScoreToGrade converts a 0..100 numeric score into Indonesian academic letter grade and 4.00 GPA weight.
func ScoreToGrade(score float64) (string, float64) {
	switch {
	case score >= 85.0:
		return "A", 4.00
	case score >= 80.0:
		return "A-", 3.75
	case score >= 75.0:
		return "B+", 3.50
	case score >= 70.0:
		return "B", 3.00
	case score >= 65.0:
		return "B-", 2.75
	case score >= 60.0:
		return "C+", 2.50
	case score >= 55.0:
		return "C", 2.00
	case score >= 45.0:
		return "D", 1.00
	default:
		return "E", 0.00
	}
}

// ValidateTransition enforces the strict grading state machine and role matrix:
//
//	DRAFT -> DRAFT (dosen)
//	DRAFT -> SUBMITTED (dosen, requires score)
//	SUBMITTED -> DRAFT (admin_prodi, admin_kampus, super_admin)
//	SUBMITTED -> APPROVED_PRODI (admin_prodi, admin_kampus, super_admin)
//	APPROVED_PRODI -> LOCKED_ACADEMIC (admin_kampus, super_admin)
//	LOCKED_ACADEMIC -> GRADE_REVISION_REQUEST (dosen, admin_prodi, admin_kampus, super_admin; requires reason)
//	GRADE_REVISION_REQUEST -> LOCKED_ACADEMIC (admin_kampus, super_admin)
func ValidateTransition(currentStatus, targetStatus, actorRole string, numericScore *float64, revisionReason string) error {
	if numericScore != nil && (*numericScore < 0 || *numericScore > 100) {
		return ErrInvalidScore
	}

	role := strings.ToLower(strings.TrimSpace(actorRole))
	isDosen := role == "dosen"
	isProdiOrAdmin := role == "admin_prodi" || role == "admin_kampus" || role == "super_admin"
	isCampusAdmin := role == "admin_kampus" || role == "super_admin"

	switch currentStatus {
	case StatusDraft:
		switch targetStatus {
		case StatusDraft:
			if !isDosen && !isCampusAdmin {
				return ErrForbiddenRole
			}
			return nil
		case StatusSubmitted:
			if !isDosen && !isCampusAdmin {
				return ErrForbiddenRole
			}
			if numericScore == nil {
				return ErrScoreRequired
			}
			return nil
		default:
			return ErrInvalidTransition
		}

	case StatusSubmitted:
		switch targetStatus {
		case StatusDraft, StatusApprovedProdi:
			if !isProdiOrAdmin {
				return ErrForbiddenRole
			}
			return nil
		default:
			return ErrInvalidTransition
		}

	case StatusApprovedProdi:
		switch targetStatus {
		case StatusSubmitted:
			if !isCampusAdmin {
				return ErrForbiddenRole
			}
			return nil
		case StatusLockedAcademic:
			if !isCampusAdmin {
				return ErrForbiddenRole
			}
			return nil
		default:
			return ErrInvalidTransition
		}

	case StatusLockedAcademic:
		switch targetStatus {
		case StatusGradeRevisionRequest:
			if !isDosen && !isProdiOrAdmin {
				return ErrForbiddenRole
			}
			if strings.TrimSpace(revisionReason) == "" {
				return ErrRevisionReasonRequired
			}
			return nil
		default:
			return ErrInvalidTransition
		}

	case StatusGradeRevisionRequest:
		switch targetStatus {
		case StatusLockedAcademic:
			if !isCampusAdmin {
				return ErrForbiddenRole
			}
			return nil
		default:
			return ErrInvalidTransition
		}

	default:
		return ErrInvalidTransition
	}
}

// BuildCanonicalTranscript constructs a deterministically ordered CanonicalTranscript
// with rounded GPA and total credits for SHA-256 hashing & Ed25519 signing.
func BuildCanonicalTranscript(tenantCode, tenantName, nim, studentName string, courses []CanonicalCourseGrade) CanonicalTranscript {
	sorted := make([]CanonicalCourseGrade, len(courses))
	copy(sorted, courses)

	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].CourseCode != sorted[j].CourseCode {
			return sorted[i].CourseCode < sorted[j].CourseCode
		}
		if sorted[i].CourseName != sorted[j].CourseName {
			return sorted[i].CourseName < sorted[j].CourseName
		}
		return sorted[i].GradePoint < sorted[j].GradePoint
	})

	totalCredits := 0
	weightedSum := 0.0
	for i := range sorted {
		sorted[i].GradePoint = round2(sorted[i].GradePoint)
		totalCredits += sorted[i].Credits
		weightedSum += float64(sorted[i].Credits) * sorted[i].GradePoint
	}

	gpa := 0.0
	if totalCredits > 0 {
		gpa = round2(weightedSum / float64(totalCredits))
	}

	return CanonicalTranscript{
		TenantCode:   strings.TrimSpace(tenantCode),
		TenantName:   strings.TrimSpace(tenantName),
		NIM:          strings.TrimSpace(nim),
		StudentName:  strings.TrimSpace(studentName),
		TotalCredits: totalCredits,
		GPA:          gpa,
		Courses:      sorted,
	}
}

// MarshalCanonicalTranscript re-normalizes ordering/rounding and serializes to deterministic compact JSON.
func MarshalCanonicalTranscript(t CanonicalTranscript) ([]byte, error) {
	normalized := BuildCanonicalTranscript(t.TenantCode, t.TenantName, t.NIM, t.StudentName, t.Courses)
	return json.Marshal(normalized)
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
