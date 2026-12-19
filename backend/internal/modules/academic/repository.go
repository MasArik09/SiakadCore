package academic

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/siakadcore/backend/internal/platform/db"
)

var (
	ErrNotFound       = errors.New("academic resource not found")
	ErrConflict       = errors.New("resource already exists")
	ErrForbiddenProdi = errors.New("forbidden: admin_prodi can only manage resources in their assigned program study")
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) ListTerms(ctx context.Context, tenantID uuid.UUID) ([]AcademicTerm, error) {
	items := []AcademicTerm{}
	err := db.WithTenantTx(ctx, r.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id, tenant_id, code, name, is_active, created_at
			FROM academic_terms
			ORDER BY is_active DESC, created_at DESC, code DESC
		`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var term AcademicTerm
			if err := rows.Scan(&term.ID, &term.TenantID, &term.Code, &term.Name, &term.IsActive, &term.CreatedAt); err != nil {
				return err
			}
			items = append(items, term)
		}
		return rows.Err()
	})
	return items, err
}

func (r *Repository) ListCurriculums(ctx context.Context, tenantID uuid.UUID) ([]CurriculumVersion, error) {
	items := []CurriculumVersion{}
	err := db.WithTenantTx(ctx, r.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id, tenant_id, program_study_id, name, is_active, created_at
			FROM curriculum_versions
			ORDER BY is_active DESC, created_at DESC, name ASC
		`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var cv CurriculumVersion
			if err := rows.Scan(&cv.ID, &cv.TenantID, &cv.ProgramStudyID, &cv.Name, &cv.IsActive, &cv.CreatedAt); err != nil {
				return err
			}
			items = append(items, cv)
		}
		return rows.Err()
	})
	return items, err
}

func (r *Repository) CreateCurriculum(ctx context.Context, tenantID uuid.UUID, allowedProdiID *uuid.UUID, req CreateCurriculumRequest) (CurriculumVersion, error) {
	if allowedProdiID != nil && req.ProgramStudyID != *allowedProdiID {
		return CurriculumVersion{}, ErrForbiddenProdi
	}
	active := true
	if req.IsActive != nil {
		active = *req.IsActive
	}
	var cv CurriculumVersion
	err := db.WithTenantTx(ctx, r.pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			INSERT INTO curriculum_versions (tenant_id, program_study_id, name, is_active)
			VALUES ($1, $2, $3, $4)
			RETURNING id, tenant_id, program_study_id, name, is_active, created_at
		`, tenantID, req.ProgramStudyID, req.Name, active).
			Scan(&cv.ID, &cv.TenantID, &cv.ProgramStudyID, &cv.Name, &cv.IsActive, &cv.CreatedAt)
	})
	return cv, mapPGError(err)
}

func (r *Repository) ListCourses(ctx context.Context, tenantID uuid.UUID, curriculumID *uuid.UUID) ([]Course, error) {
	items := []Course{}
	err := db.WithTenantTx(ctx, r.pool, tenantID, func(tx pgx.Tx) error {
		var rows pgx.Rows
		var err error
		if curriculumID != nil && *curriculumID != uuid.Nil {
			rows, err = tx.Query(ctx, `
				SELECT id, tenant_id, curriculum_version_id, code, name, credits, created_at
				FROM courses
				WHERE curriculum_version_id = $1
				ORDER BY code ASC
			`, *curriculumID)
		} else {
			rows, err = tx.Query(ctx, `
				SELECT id, tenant_id, curriculum_version_id, code, name, credits, created_at
				FROM courses
				ORDER BY code ASC
			`)
		}
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var c Course
			if err := rows.Scan(&c.ID, &c.TenantID, &c.CurriculumVersionID, &c.Code, &c.Name, &c.Credits, &c.CreatedAt); err != nil {
				return err
			}
			items = append(items, c)
		}
		return rows.Err()
	})
	return items, err
}

func (r *Repository) CreateCourse(ctx context.Context, tenantID uuid.UUID, allowedProdiID *uuid.UUID, req CreateCourseRequest) (Course, error) {
	var c Course
	err := db.WithTenantTx(ctx, r.pool, tenantID, func(tx pgx.Tx) error {
		if allowedProdiID != nil {
			var prodiID uuid.UUID
			if err := tx.QueryRow(ctx, `SELECT program_study_id FROM curriculum_versions WHERE id = $1`, req.CurriculumVersionID).Scan(&prodiID); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrNotFound
				}
				return err
			}
			if prodiID != *allowedProdiID {
				return ErrForbiddenProdi
			}
		}
		return tx.QueryRow(ctx, `
			INSERT INTO courses (tenant_id, curriculum_version_id, code, name, credits)
			VALUES ($1, $2, $3, $4, $5)
			RETURNING id, tenant_id, curriculum_version_id, code, name, credits, created_at
		`, tenantID, req.CurriculumVersionID, req.Code, req.Name, req.Credits).
			Scan(&c.ID, &c.TenantID, &c.CurriculumVersionID, &c.Code, &c.Name, &c.Credits, &c.CreatedAt)
	})
	return c, mapPGError(err)
}

func (r *Repository) ListPrerequisites(ctx context.Context, tenantID, curriculumID uuid.UUID) ([]Prerequisite, error) {
	items := []Prerequisite{}
	err := db.WithTenantTx(ctx, r.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT cp.course_id, c.code, c.name,
			       cp.prerequisite_course_id, p.code, p.name,
			       cp.min_grade_point::float8
			FROM course_prerequisites cp
			JOIN courses c ON c.id = cp.course_id
			JOIN courses p ON p.id = cp.prerequisite_course_id
			WHERE c.curriculum_version_id = $1 AND p.curriculum_version_id = $1
			ORDER BY c.code ASC, p.code ASC
		`, curriculumID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var pr Prerequisite
			if err := rows.Scan(
				&pr.CourseID, &pr.CourseCode, &pr.CourseName,
				&pr.PrerequisiteCourseID, &pr.PrerequisiteCode, &pr.PrerequisiteName,
				&pr.MinGradePoint,
			); err != nil {
				return err
			}
			items = append(items, pr)
		}
		return rows.Err()
	})
	return items, err
}

// AddPrerequisite loads the curriculum graph under an RLS transaction, enforces ABAC for admin_prodi,
// validates it with Kahn's algorithm, and inserts the edge only if no cycle is introduced.
func (r *Repository) AddPrerequisite(ctx context.Context, tenantID, curriculumID uuid.UUID, allowedProdiID *uuid.UUID, req AddPrerequisiteRequest) (Prerequisite, error) {
	minGP := 2.00
	if req.MinGradePoint != nil {
		minGP = *req.MinGradePoint
	}

	var result Prerequisite
	err := db.WithTenantTx(ctx, r.pool, tenantID, func(tx pgx.Tx) error {
		// Lock curriculum row to serialize concurrent DAG edits for this version.
		var lockedID, prodiID uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT id, program_study_id FROM curriculum_versions WHERE id = $1 FOR UPDATE`, curriculumID).Scan(&lockedID, &prodiID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if allowedProdiID != nil && prodiID != *allowedProdiID {
			return ErrForbiddenProdi
		}

		// Verify both courses belong to this curriculum.
		var count int
		if err := tx.QueryRow(ctx, `
			SELECT count(*) FROM courses
			WHERE curriculum_version_id = $1 AND id = ANY($2)
		`, curriculumID, []uuid.UUID{req.CourseID, req.PrerequisiteCourseID}).Scan(&count); err != nil {
			return err
		}
		if req.CourseID == req.PrerequisiteCourseID {
			return ErrSelfPrerequisite
		}
		if count != 2 {
			return ErrNotFound
		}

		// Load all course nodes in curriculum.
		nodeRows, err := tx.Query(ctx, `SELECT id FROM courses WHERE curriculum_version_id = $1`, curriculumID)
		if err != nil {
			return err
		}
		var nodes []uuid.UUID
		for nodeRows.Next() {
			var id uuid.UUID
			if err := nodeRows.Scan(&id); err != nil {
				nodeRows.Close()
				return err
			}
			nodes = append(nodes, id)
		}
		if err := nodeRows.Err(); err != nil {
			nodeRows.Close()
			return err
		}
		nodeRows.Close()

		// Load existing prerequisite edges in curriculum.
		edgeRows, err := tx.Query(ctx, `
			SELECT cp.prerequisite_course_id, cp.course_id
			FROM course_prerequisites cp
			JOIN courses c ON c.id = cp.course_id
			WHERE c.curriculum_version_id = $1
		`, curriculumID)
		if err != nil {
			return err
		}
		var edges []Edge
		for edgeRows.Next() {
			var e Edge
			if err := edgeRows.Scan(&e.PrerequisiteID, &e.CourseID); err != nil {
				edgeRows.Close()
				return err
			}
			edges = append(edges, e)
		}
		if err := edgeRows.Err(); err != nil {
			edgeRows.Close()
			return err
		}
		edgeRows.Close()

		candidate := Edge{PrerequisiteID: req.PrerequisiteCourseID, CourseID: req.CourseID}
		if _, err := ValidateDAG(nodes, edges, candidate); err != nil {
			return err
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO course_prerequisites (tenant_id, course_id, prerequisite_course_id, min_grade_point)
			VALUES ($1, $2, $3, $4)
		`, tenantID, req.CourseID, req.PrerequisiteCourseID, minGP); err != nil {
			return err
		}

		return tx.QueryRow(ctx, `
			SELECT cp.course_id, c.code, c.name,
			       cp.prerequisite_course_id, p.code, p.name,
			       cp.min_grade_point::float8
			FROM course_prerequisites cp
			JOIN courses c ON c.id = cp.course_id
			JOIN courses p ON p.id = cp.prerequisite_course_id
			WHERE cp.course_id = $1 AND cp.prerequisite_course_id = $2
		`, req.CourseID, req.PrerequisiteCourseID).Scan(
			&result.CourseID, &result.CourseCode, &result.CourseName,
			&result.PrerequisiteCourseID, &result.PrerequisiteCode, &result.PrerequisiteName,
			&result.MinGradePoint,
		)
	})
	return result, mapPGError(err)
}

func (r *Repository) DeletePrerequisite(ctx context.Context, tenantID, curriculumID, courseID, prereqID uuid.UUID, allowedProdiID *uuid.UUID) error {
	return db.WithTenantTx(ctx, r.pool, tenantID, func(tx pgx.Tx) error {
		if allowedProdiID != nil {
			var prodiID uuid.UUID
			if err := tx.QueryRow(ctx, `SELECT program_study_id FROM curriculum_versions WHERE id = $1`, curriculumID).Scan(&prodiID); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrNotFound
				}
				return err
			}
			if prodiID != *allowedProdiID {
				return ErrForbiddenProdi
			}
		}
		tag, err := tx.Exec(ctx, `
			DELETE FROM course_prerequisites cp
			USING courses c
			WHERE cp.course_id = c.id
			  AND c.curriculum_version_id = $1
			  AND cp.course_id = $2
			  AND cp.prerequisite_course_id = $3
		`, curriculumID, courseID, prereqID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func (r *Repository) ListClasses(ctx context.Context, tenantID uuid.UUID, termID *uuid.UUID) ([]ClassSection, error) {
	items := []ClassSection{}
	err := db.WithTenantTx(ctx, r.pool, tenantID, func(tx pgx.Tx) error {
		query := `
			SELECT cs.id, cs.tenant_id, cs.term_id, cs.course_id, c.curriculum_version_id,
			       c.code, c.name, c.credits,
			       cs.lecturer_id, COALESCE(u.full_name, u.email),
			       cs.section_code, cs.day_of_week,
			       to_char(cs.start_time, 'HH24:MI'), to_char(cs.end_time, 'HH24:MI'),
			       cs.quota, cs.enrolled_count,
			       (cs.quota - cs.enrolled_count) AS remaining_quota,
			       COALESCE(
			           (SELECT array_agg(p.code || ' (min ' || trim(trailing '0' from trim(trailing '.' from cp.min_grade_point::text)) || ')' ORDER BY p.code)
			            FROM course_prerequisites cp
			            JOIN courses p ON p.id = cp.prerequisite_course_id
			            WHERE cp.course_id = c.id),
			           ARRAY[]::text[]
			       ) AS prerequisites
			FROM class_sections cs
			JOIN courses c ON c.id = cs.course_id
			JOIN users u ON u.id = cs.lecturer_id
		`
		var rows pgx.Rows
		var err error
		if termID != nil && *termID != uuid.Nil {
			rows, err = tx.Query(ctx, query+` WHERE cs.term_id = $1 ORDER BY c.code ASC, cs.section_code ASC`, *termID)
		} else {
			rows, err = tx.Query(ctx, query+` JOIN academic_terms at ON at.id = cs.term_id WHERE at.is_active = TRUE ORDER BY c.code ASC, cs.section_code ASC`)
		}
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var cs ClassSection
			if err := rows.Scan(
				&cs.ID, &cs.TenantID, &cs.TermID, &cs.CourseID, &cs.CurriculumVersionID,
				&cs.CourseCode, &cs.CourseName, &cs.Credits,
				&cs.LecturerID, &cs.LecturerName,
				&cs.SectionCode, &cs.DayOfWeek,
				&cs.StartTime, &cs.EndTime,
				&cs.Quota, &cs.EnrolledCount, &cs.RemainingQuota,
				&cs.Prerequisites,
			); err != nil {
				return err
			}
			items = append(items, cs)
		}
		return rows.Err()
	})
	return items, err
}

func (r *Repository) CreateClass(ctx context.Context, tenantID uuid.UUID, allowedProdiID *uuid.UUID, req CreateClassSectionRequest) (ClassSection, error) {
	var cs ClassSection
	err := db.WithTenantTx(ctx, r.pool, tenantID, func(tx pgx.Tx) error {
		if allowedProdiID != nil {
			var prodiID uuid.UUID
			if err := tx.QueryRow(ctx, `
				SELECT cv.program_study_id
				FROM courses c
				JOIN curriculum_versions cv ON cv.id = c.curriculum_version_id
				WHERE c.id = $1
			`, req.CourseID).Scan(&prodiID); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrNotFound
				}
				return err
			}
			if prodiID != *allowedProdiID {
				return ErrForbiddenProdi
			}
		}
		var id uuid.UUID
		if err := tx.QueryRow(ctx, `
			INSERT INTO class_sections (tenant_id, term_id, course_id, lecturer_id, section_code, day_of_week, start_time, end_time, quota)
			VALUES ($1, $2, $3, $4, $5, $6, $7::time, $8::time, $9)
			RETURNING id
		`, tenantID, req.TermID, req.CourseID, req.LecturerID, req.SectionCode, req.DayOfWeek, req.StartTime, req.EndTime, req.Quota).Scan(&id); err != nil {
			return err
		}

		return tx.QueryRow(ctx, `
			SELECT cs.id, cs.tenant_id, cs.term_id, cs.course_id, c.curriculum_version_id,
			       c.code, c.name, c.credits,
			       cs.lecturer_id, COALESCE(u.full_name, u.email),
			       cs.section_code, cs.day_of_week,
			       to_char(cs.start_time, 'HH24:MI'), to_char(cs.end_time, 'HH24:MI'),
			       cs.quota, cs.enrolled_count, (cs.quota - cs.enrolled_count)
			FROM class_sections cs
			JOIN courses c ON c.id = cs.course_id
			JOIN users u ON u.id = cs.lecturer_id
			WHERE cs.id = $1
		`, id).Scan(
			&cs.ID, &cs.TenantID, &cs.TermID, &cs.CourseID, &cs.CurriculumVersionID,
			&cs.CourseCode, &cs.CourseName, &cs.Credits,
			&cs.LecturerID, &cs.LecturerName,
			&cs.SectionCode, &cs.DayOfWeek,
			&cs.StartTime, &cs.EndTime,
			&cs.Quota, &cs.EnrolledCount, &cs.RemainingQuota,
		)
	})
	if err == nil {
		cs.Prerequisites = []string{}
	}
	return cs, mapPGError(err)
}

func mapPGError(err error) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return ErrConflict
		case "23503":
			return ErrNotFound
		}
	}
	return err
}
