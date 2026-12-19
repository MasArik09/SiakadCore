package enrollment

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/siakadcore/backend/internal/platform/db"
)

var (
	ErrEmptySelection    = errors.New("class_section_ids must contain at least one valid UUID")
	ErrClassNotFound     = errors.New("one or more class sections were not found")
	ErrMixedTerms        = errors.New("all class sections in a KRS submission must belong to the same term")
	ErrQuotaExceeded     = errors.New("class quota is full")
	ErrAlreadyEnrolled   = errors.New("student is already enrolled in one of the selected classes or courses")
	ErrEnrollmentNotFound = errors.New("enrollment not found")
	ErrNotAdvisor         = errors.New("forbidden: you are not the assigned academic advisor for this student")
	ErrInvalidStatus      = errors.New("status must be APPROVED or DROPPED")
	ErrTuitionUnpaid      = errors.New("UKT semester aktif belum lunas; selesaikan pembayaran di menu Tagihan UKT sebelum mengajukan KRS")
)

// BillingChecker is the narrow cross-module contract from billing into enrollment (Modular Monolith).
type BillingChecker interface {
	HasPaidInvoice(ctx context.Context, tenantID, studentID, termID uuid.UUID) (bool, error)
}

type ValidationError struct {
	Message string
	Details []string
}

func (e *ValidationError) Error() string {
	return e.Message
}

type Service struct {
	pool    *pgxpool.Pool
	quota   *QuotaGatekeeper
	billing BillingChecker
}

func NewService(pool *pgxpool.Pool, quota *QuotaGatekeeper, billing BillingChecker) *Service {
	return &Service{pool: pool, quota: quota, billing: billing}
}

type sectionMeta struct {
	ID          uuid.UUID
	TermID      uuid.UUID
	CourseID    uuid.UUID
	CourseCode  string
	CourseName  string
	Credits     int
	SectionCode string
	DayOfWeek   int16
	StartTime   string
	EndTime     string
}

// SubmitKRS executes the hybrid concurrency pipeline from DESIGN.md:
// 1. Pre-lock academic validation (credits limit, duplicates, schedule conflict, DAG prerequisites)
// 2. Deterministic ascending UUID lock ordering
// 3. Redis atomic Lua gatekeeper (fast 409 rejection without touching PG write locks)
// 4. PostgreSQL WithTenantTx + SELECT ... FOR UPDATE (ORDER BY id ASC)
// 5. Compensating Redis INCR rollback if PostgreSQL fails for any reason.
func (s *Service) SubmitKRS(ctx context.Context, tenantID, studentID uuid.UUID, req SubmitKRSRequest) ([]Enrollment, error) {
	sortedIDs := SortAndDedupeIDs(req.ClassSectionIDs)
	if len(sortedIDs) == 0 {
		return nil, ErrEmptySelection
	}

	var targetTermID uuid.UUID

	// Step 1: Pre-lock academic validation inside an RLS-scoped transaction.
	err := db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		requested, err := loadSections(ctx, tx, sortedIDs)
		if err != nil {
			return err
		}
		if len(requested) != len(sortedIDs) {
			return ErrClassNotFound
		}

		targetTermID = req.TermID
		if targetTermID == uuid.Nil {
			targetTermID = requested[0].TermID
		}

		seenCoursesInBatch := make(map[uuid.UUID]struct{}, len(requested))
		requestedCredits := 0
		requestedSlots := make([]ScheduleSlot, 0, len(requested))
		requestedCourseIDs := make([]uuid.UUID, 0, len(requested))

		for _, sec := range requested {
			if sec.TermID != targetTermID {
				return ErrMixedTerms
			}
			if _, dup := seenCoursesInBatch[sec.CourseID]; dup {
				return fmt.Errorf("%w: duplicate course %s in batch", ErrAlreadyEnrolled, sec.CourseCode)
			}
			seenCoursesInBatch[sec.CourseID] = struct{}{}
			requestedCredits += sec.Credits
			requestedCourseIDs = append(requestedCourseIDs, sec.CourseID)
			requestedSlots = append(requestedSlots, ScheduleSlot{
				ClassSectionID: sec.ID,
				CourseCode:     sec.CourseCode,
				SectionCode:    sec.SectionCode,
				DayOfWeek:      sec.DayOfWeek,
				StartTime:      sec.StartTime,
				EndTime:        sec.EndTime,
			})
		}

		existing, err := loadActiveStudentEnrollments(ctx, tx, studentID, targetTermID)
		if err != nil {
			return err
		}

		existingCredits := 0
		existingSlots := make([]ScheduleSlot, 0, len(existing))
		for _, ex := range existing {
			existingCredits += ex.Credits
			if _, dupCourse := seenCoursesInBatch[ex.CourseID]; dupCourse {
				return fmt.Errorf("%w: already enrolled in %s", ErrAlreadyEnrolled, ex.CourseCode)
			}
			for _, id := range sortedIDs {
				if ex.ID == id {
					return ErrAlreadyEnrolled
				}
			}
			existingSlots = append(existingSlots, ScheduleSlot{
				ClassSectionID: ex.ID,
				CourseCode:     ex.CourseCode,
				SectionCode:    ex.SectionCode,
				DayOfWeek:      ex.DayOfWeek,
				StartTime:      ex.StartTime,
				EndTime:        ex.EndTime,
			})
		}

		var lastIPS *float64
		if err := tx.QueryRow(ctx, `SELECT last_ips::float8 FROM users WHERE id = $1`, studentID).Scan(&lastIPS); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		maxCredits := MaxCreditsForIPS(lastIPS)

		if existingCredits+requestedCredits > maxCredits {
			return &ValidationError{
				Message: fmt.Sprintf("credit limit exceeded: %d existing + %d requested > %d max SKS", existingCredits, requestedCredits, maxCredits),
			}
		}

		if msg, conflict := FindScheduleConflict(requestedSlots, existingSlots); conflict {
			return &ValidationError{Message: msg}
		}

		missingPrereqs, err := checkPrerequisites(ctx, tx, studentID, requestedCourseIDs)
		if err != nil {
			return err
		}
		if len(missingPrereqs) > 0 {
			return &ValidationError{
				Message: "unmet course prerequisites: " + strings.Join(missingPrereqs, "; "),
				Details: missingPrereqs,
			}
		}

		return nil
	})
	if err != nil {
		return nil, err
	}

	// Step 1B: Cross-module billing check — student must have a PAID tuition invoice for targetTermID (PRD F-2.2 & Fase 3.2).
	if s.billing != nil {
		paid, payErr := s.billing.HasPaidInvoice(ctx, tenantID, studentID, targetTermID)
		if payErr != nil {
			return nil, fmt.Errorf("check tuition payment status: %w", payErr)
		}
		if !paid {
			return nil, ErrTuitionUnpaid
		}
	}

	// Step 2 & 3: Redis atomic Lua gatekeeper in deterministic ascending UUID order.
	acquired, exhaustedID, err := s.quota.AcquireBatch(ctx, tenantID, sortedIDs)
	if err != nil {
		return nil, fmt.Errorf("redis quota gatekeeper: %w", err)
	}
	if exhaustedID != uuid.Nil {
		return nil, fmt.Errorf("%w (class_section_id=%s)", ErrQuotaExceeded, exhaustedID)
	}

	committed := false
	defer func() {
		if !committed {
			s.quota.ReleaseBatch(tenantID, acquired)
		}
	}()

	// Step 4: PostgreSQL commit with SELECT ... FOR UPDATE ordered ascending by id.
	createdIDs := make([]uuid.UUID, 0, len(sortedIDs))
	err = db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id, quota, enrolled_count
			FROM class_sections
			WHERE id = ANY($1)
			ORDER BY id ASC
			FOR UPDATE
		`, sortedIDs)
		if err != nil {
			return err
		}

		type lockRow struct {
			quota    int
			enrolled int
		}
		locked := make(map[uuid.UUID]lockRow, len(sortedIDs))
		for rows.Next() {
			var id uuid.UUID
			var q, e int
			if err := rows.Scan(&id, &q, &e); err != nil {
				rows.Close()
				return err
			}
			locked[id] = lockRow{quota: q, enrolled: e}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()

		for _, id := range sortedIDs {
			lr, ok := locked[id]
			if !ok {
				return ErrClassNotFound
			}
			if lr.enrolled >= lr.quota {
				return fmt.Errorf("%w (class_section_id=%s)", ErrQuotaExceeded, id)
			}

			var enrollmentID uuid.UUID
			err := tx.QueryRow(ctx, `
				INSERT INTO enrollments (tenant_id, student_id, class_section_id, term_id, status)
				VALUES ($1, $2, $3, $4, 'PENDING_APPROVAL')
				RETURNING id
			`, tenantID, studentID, id, targetTermID).Scan(&enrollmentID)
			if err != nil {
				var pgErr *pgconn.PgError
				if errors.As(err, &pgErr) && pgErr.Code == "23505" {
					return ErrAlreadyEnrolled
				}
				return err
			}

			if _, err := tx.Exec(ctx, `
				UPDATE class_sections
				SET enrolled_count = enrolled_count + 1
				WHERE id = $1
			`, id); err != nil {
				return err
			}
			createdIDs = append(createdIDs, enrollmentID)
		}
		return nil
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23514" {
			return nil, ErrQuotaExceeded
		}
		return nil, err
	}

	committed = true

	// Return hydrated enrollment records.
	return s.listEnrollmentsByIDs(ctx, tenantID, createdIDs)
}

func (s *Service) ListMyEnrollments(ctx context.Context, tenantID, studentID uuid.UUID, termID *uuid.UUID) ([]Enrollment, error) {
	items := []Enrollment{}
	err := db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		query := baseEnrollmentSelect + ` WHERE e.student_id = $1 AND e.status <> 'DROPPED'`
		var rows pgx.Rows
		var err error
		if termID != nil && *termID != uuid.Nil {
			rows, err = tx.Query(ctx, query+` AND e.term_id = $2 ORDER BY c.code ASC`, studentID, *termID)
		} else {
			rows, err = tx.Query(ctx, query+` AND EXISTS (SELECT 1 FROM academic_terms at WHERE at.id = e.term_id AND at.is_active = TRUE) ORDER BY e.created_at DESC, c.code ASC`, studentID)
		}
		if err != nil {
			return err
		}
		defer rows.Close()
		items, err = scanEnrollments(rows)
		return err
	})
	return items, err
}

func (s *Service) GetStudentCreditAllowance(ctx context.Context, tenantID, studentID uuid.UUID) (int, *float64, error) {
	var lastIPS *float64
	err := db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT last_ips::float8 FROM users WHERE id = $1`, studentID).Scan(&lastIPS)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	})
	return MaxCreditsForIPS(lastIPS), lastIPS, err
}

func (s *Service) ListCompletedCourses(ctx context.Context, tenantID, studentID uuid.UUID) ([]CompletedCourse, error) {
	items := []CompletedCourse{}
	err := db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT scc.course_id, c.code, c.name, c.credits, scc.grade_point::float8
			FROM student_completed_courses scc
			JOIN courses c ON c.id = scc.course_id
			WHERE scc.student_id = $1
			ORDER BY c.code ASC
		`, studentID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var cc CompletedCourse
			if err := rows.Scan(&cc.CourseID, &cc.CourseCode, &cc.CourseName, &cc.Credits, &cc.GradePoint); err != nil {
				return err
			}
			items = append(items, cc)
		}
		return rows.Err()
	})
	return items, err
}

func (s *Service) ListAdviseeEnrollments(ctx context.Context, tenantID, advisorID uuid.UUID) ([]Enrollment, error) {
	items := []Enrollment{}
	err := db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, baseEnrollmentSelect+`
			WHERE stu.advisor_id = $1
			  AND e.status <> 'DROPPED'
			  AND stu.email NOT LIKE 'loadtest-%'
			  AND EXISTS (SELECT 1 FROM academic_terms at WHERE at.id = e.term_id AND at.is_active = TRUE)
			ORDER BY
				CASE e.status WHEN 'PENDING_APPROVAL' THEN 0 ELSE 1 END,
				stu.full_name ASC,
				c.code ASC
		`, advisorID)
		if err != nil {
			return err
		}
		defer rows.Close()
		items, err = scanEnrollments(rows)
		return err
	})
	return items, err
}

// ApproveOrDrop validates ABAC ownership (student.advisor_id == advisorID) before transitioning status.
func (s *Service) ApproveOrDrop(ctx context.Context, tenantID, advisorID, enrollmentID uuid.UUID, nextStatus string) (Enrollment, error) {
	nextStatus = strings.ToUpper(strings.TrimSpace(nextStatus))
	if nextStatus == "" {
		nextStatus = "APPROVED"
	}
	if nextStatus != "APPROVED" && nextStatus != "DROPPED" {
		return Enrollment{}, ErrInvalidStatus
	}

	var releasedSectionID uuid.UUID
	var syncedRemaining int
	err := db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var currentStatus string
		var classSectionID uuid.UUID
		var studentAdvisorID *uuid.UUID

		err := tx.QueryRow(ctx, `
			SELECT e.status, e.class_section_id, u.advisor_id
			FROM enrollments e
			JOIN users u ON u.id = e.student_id
			WHERE e.id = $1
			FOR UPDATE OF e
		`, enrollmentID).Scan(&currentStatus, &classSectionID, &studentAdvisorID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrEnrollmentNotFound
			}
			return err
		}

		if studentAdvisorID == nil || *studentAdvisorID != advisorID {
			return ErrNotAdvisor
		}
		if currentStatus == nextStatus {
			return nil
		}

		if _, err := tx.Exec(ctx, `UPDATE enrollments SET status = $1 WHERE id = $2`, nextStatus, enrollmentID); err != nil {
			return err
		}

		if nextStatus == "DROPPED" && currentStatus != "DROPPED" {
			if err := tx.QueryRow(ctx, `
				UPDATE class_sections
				SET enrolled_count = GREATEST(enrolled_count - 1, 0)
				WHERE id = $1
				RETURNING (quota - enrolled_count)
			`, classSectionID).Scan(&syncedRemaining); err != nil {
				return err
			}
			releasedSectionID = classSectionID
		}
		return nil
	})
	if err != nil {
		return Enrollment{}, err
	}

	if releasedSectionID != uuid.Nil {
		if syncErr := s.quota.SetClassQuota(ctx, tenantID, releasedSectionID, syncedRemaining); syncErr != nil {
			log.Printf("warn: failed to resync redis quota after drop for class %s: %v", releasedSectionID, syncErr)
		}
	}

	list, err := s.listEnrollmentsByIDs(ctx, tenantID, []uuid.UUID{enrollmentID})
	if err != nil || len(list) == 0 {
		return Enrollment{}, err
	}
	return list[0], nil
}

func (s *Service) SyncTenantQuotas(ctx context.Context, tenantID uuid.UUID) (int, error) {
	synced := 0
	err := db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, (quota - enrolled_count) FROM class_sections`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id uuid.UUID
			var remaining int
			if err := rows.Scan(&id, &remaining); err != nil {
				return err
			}
			if err := s.quota.SetClassQuota(ctx, tenantID, id, remaining); err != nil {
				return err
			}
			synced++
		}
		return rows.Err()
	})
	return synced, err
}

func (s *Service) listEnrollmentsByIDs(ctx context.Context, tenantID uuid.UUID, ids []uuid.UUID) ([]Enrollment, error) {
	items := []Enrollment{}
	err := db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, baseEnrollmentSelect+` WHERE e.id = ANY($1) ORDER BY c.code ASC`, ids)
		if err != nil {
			return err
		}
		defer rows.Close()
		items, err = scanEnrollments(rows)
		return err
	})
	return items, err
}

const baseEnrollmentSelect = `
	SELECT e.id, e.tenant_id, e.student_id,
	       COALESCE(stu.full_name, stu.email), stu.email,
	       e.class_section_id, e.term_id,
	       c.id, c.code, c.name, c.credits,
	       cs.section_code, cs.day_of_week,
	       to_char(cs.start_time, 'HH24:MI'), to_char(cs.end_time, 'HH24:MI'),
	       COALESCE(lec.full_name, lec.email),
	       e.status, e.created_at
	FROM enrollments e
	JOIN class_sections cs ON cs.id = e.class_section_id
	JOIN courses c ON c.id = cs.course_id
	JOIN users stu ON stu.id = e.student_id
	JOIN users lec ON lec.id = cs.lecturer_id
`

func scanEnrollments(rows pgx.Rows) ([]Enrollment, error) {
	items := []Enrollment{}
	for rows.Next() {
		var e Enrollment
		if err := rows.Scan(
			&e.ID, &e.TenantID, &e.StudentID,
			&e.StudentName, &e.StudentEmail,
			&e.ClassSectionID, &e.TermID,
			&e.CourseID, &e.CourseCode, &e.CourseName, &e.Credits,
			&e.SectionCode, &e.DayOfWeek,
			&e.StartTime, &e.EndTime,
			&e.LecturerName,
			&e.Status, &e.CreatedAt,
		); err != nil {
			return nil, err
		}
		items = append(items, e)
	}
	return items, rows.Err()
}

func loadSections(ctx context.Context, tx pgx.Tx, ids []uuid.UUID) ([]sectionMeta, error) {
	rows, err := tx.Query(ctx, `
		SELECT cs.id, cs.term_id, c.id, c.code, c.name, c.credits,
		       cs.section_code, cs.day_of_week,
		       to_char(cs.start_time, 'HH24:MI'), to_char(cs.end_time, 'HH24:MI')
		FROM class_sections cs
		JOIN courses c ON c.id = cs.course_id
		WHERE cs.id = ANY($1)
	`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []sectionMeta
	for rows.Next() {
		var m sectionMeta
		if err := rows.Scan(&m.ID, &m.TermID, &m.CourseID, &m.CourseCode, &m.CourseName, &m.Credits, &m.SectionCode, &m.DayOfWeek, &m.StartTime, &m.EndTime); err != nil {
			return nil, err
		}
		items = append(items, m)
	}
	return items, rows.Err()
}

func loadActiveStudentEnrollments(ctx context.Context, tx pgx.Tx, studentID, termID uuid.UUID) ([]sectionMeta, error) {
	rows, err := tx.Query(ctx, `
		SELECT cs.id, cs.term_id, c.id, c.code, c.name, c.credits,
		       cs.section_code, cs.day_of_week,
		       to_char(cs.start_time, 'HH24:MI'), to_char(cs.end_time, 'HH24:MI')
		FROM enrollments e
		JOIN class_sections cs ON cs.id = e.class_section_id
		JOIN courses c ON c.id = cs.course_id
		WHERE e.student_id = $1 AND e.term_id = $2 AND e.status <> 'DROPPED'
	`, studentID, termID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []sectionMeta
	for rows.Next() {
		var m sectionMeta
		if err := rows.Scan(&m.ID, &m.TermID, &m.CourseID, &m.CourseCode, &m.CourseName, &m.Credits, &m.SectionCode, &m.DayOfWeek, &m.StartTime, &m.EndTime); err != nil {
			return nil, err
		}
		items = append(items, m)
	}
	return items, rows.Err()
}

func checkPrerequisites(ctx context.Context, tx pgx.Tx, studentID uuid.UUID, courseIDs []uuid.UUID) ([]string, error) {
	rows, err := tx.Query(ctx, `
		SELECT c.code, p.code, cp.min_grade_point::float8
		FROM course_prerequisites cp
		JOIN courses c ON c.id = cp.course_id
		JOIN courses p ON p.id = cp.prerequisite_course_id
		WHERE cp.course_id = ANY($1)
		  AND NOT EXISTS (
		      SELECT 1
		      FROM student_completed_courses scc
		      WHERE scc.student_id = $2
		        AND scc.grade_point >= cp.min_grade_point
		        AND (
		            scc.course_id = cp.prerequisite_course_id
		            OR EXISTS (
		                SELECT 1
		                FROM course_equivalencies ce
		                WHERE (ce.old_course_id = scc.course_id AND ce.new_course_id = cp.prerequisite_course_id)
		                   OR (ce.new_course_id = scc.course_id AND ce.old_course_id = cp.prerequisite_course_id)
		            )
		        )
		  )
		ORDER BY c.code ASC, p.code ASC
	`, courseIDs, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var missing []string
	for rows.Next() {
		var courseCode, prereqCode string
		var minGP float64
		if err := rows.Scan(&courseCode, &prereqCode, &minGP); err != nil {
			return nil, err
		}
		missing = append(missing, fmt.Sprintf("%s requires %s (min %.2f)", courseCode, prereqCode, minGP))
	}
	return missing, rows.Err()
}
