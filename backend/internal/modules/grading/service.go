package grading

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/siakadcore/backend/internal/platform/crypto"
	"github.com/siakadcore/backend/internal/platform/db"
)

type Service struct {
	pool             *pgxpool.Pool
	asynqClient      *asynq.Client
	encryptionSecret string
	storageDir       string
	appPublicURL     string
}

func NewService(pool *pgxpool.Pool, asynqClient *asynq.Client, encryptionSecret, storageDir, appPublicURL string) *Service {
	if strings.TrimSpace(storageDir) == "" {
		storageDir = "/var/lib/siakadcore/transcripts"
	}
	if strings.TrimSpace(appPublicURL) == "" {
		appPublicURL = "http://localhost:3000"
	}
	return &Service{
		pool:             pool,
		asynqClient:      asynqClient,
		encryptionSecret: encryptionSecret,
		storageDir:       storageDir,
		appPublicURL:     strings.TrimRight(appPublicURL, "/"),
	}
}

const baseGradeSelect = `
	SELECT g.id, g.tenant_id, g.enrollment_id,
	       e.student_id, COALESCE(stu.full_name, stu.email), stu.nim, stu.email,
	       e.class_section_id, cs.section_code,
	       e.term_id, at.code, at.name,
	       c.id, c.code, c.name, c.credits,
	       cv.program_study_id,
	       cs.lecturer_id, COALESCE(lec.full_name, lec.email),
	       g.numeric_score::float8, g.letter_grade, g.grade_point::float8,
	       g.status, g.revision_reason, g.created_at, g.updated_at
	FROM grades g
	JOIN enrollments e ON e.id = g.enrollment_id
	JOIN users stu ON stu.id = e.student_id
	JOIN class_sections cs ON cs.id = e.class_section_id
	JOIN users lec ON lec.id = cs.lecturer_id
	JOIN courses c ON c.id = cs.course_id
	JOIN curriculum_versions cv ON cv.id = c.curriculum_version_id
	JOIN academic_terms at ON at.id = e.term_id
`

func scanGradeRow(row pgx.Row) (Grade, error) {
	var g Grade
	err := row.Scan(
		&g.ID, &g.TenantID, &g.EnrollmentID,
		&g.StudentID, &g.StudentName, &g.StudentNIM, &g.StudentEmail,
		&g.ClassSectionID, &g.SectionCode,
		&g.TermID, &g.TermCode, &g.TermName,
		&g.CourseID, &g.CourseCode, &g.CourseName, &g.Credits,
		&g.ProgramStudyID,
		&g.LecturerID, &g.LecturerName,
		&g.NumericScore, &g.LetterGrade, &g.GradePoint,
		&g.Status, &g.RevisionReason, &g.CreatedAt, &g.UpdatedAt,
	)
	return g, err
}

// ListGrades lazily provisions DRAFT grade rows for APPROVED enrollments (excluding synthetic loadtest accounts)
// and returns grades scoped strictly by RLS + RBAC/ABAC.
func (s *Service) ListGrades(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string, actorProdiID *uuid.UUID) ([]Grade, error) {
	items := []Grade{}
	role := strings.ToLower(strings.TrimSpace(actorRole))

	err := db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		// Ensure every approved non-loadtest enrollment has a DRAFT grade sheet ready.
		if _, err := tx.Exec(ctx, `
			INSERT INTO grades (tenant_id, enrollment_id, status)
			SELECT e.tenant_id, e.id, 'DRAFT'
			FROM enrollments e
			JOIN users stu ON stu.id = e.student_id
			WHERE e.status = 'APPROVED'
			  AND stu.email NOT LIKE 'loadtest-%'
			ON CONFLICT (enrollment_id) DO NOTHING
		`); err != nil {
			return err
		}

		where := ` WHERE e.status = 'APPROVED' AND stu.email NOT LIKE 'loadtest-%'`
		args := []any{}
		switch role {
		case "mahasiswa":
			where += ` AND e.student_id = $1`
			args = append(args, actorID)
		case "dosen":
			where += ` AND cs.lecturer_id = $1`
			args = append(args, actorID)
		case "admin_prodi":
			if actorProdiID != nil && *actorProdiID != uuid.Nil {
				where += ` AND cv.program_study_id = $1`
				args = append(args, *actorProdiID)
			}
		}

		order := ` ORDER BY at.is_active DESC, at.code DESC, stu.full_name ASC, c.code ASC`
		rows, err := tx.Query(ctx, baseGradeSelect+where+order, args...)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			g, err := scanGradeRow(rows)
			if err != nil {
				return err
			}
			items = append(items, g)
		}
		return rows.Err()
	})
	return items, err
}

type gradeAuditSnapshot struct {
	Status         string   `json:"status"`
	NumericScore   *float64 `json:"numeric_score"`
	LetterGrade    *string  `json:"letter_grade"`
	GradePoint     *float64 `json:"grade_point"`
	RevisionReason string   `json:"revision_reason,omitempty"`
	CourseCode     string   `json:"course_code"`
	StudentNIM     *string  `json:"student_nim,omitempty"`
	StudentName    string   `json:"student_name"`
}

// TransitionGrade executes a single ACID transaction that:
// 1. Locks the grade row (FOR UPDATE) & enforces ABAC (lecturer / program study)
// 2. Validates the strict grading state machine
// 3. Updates grade score/status and syncs student_completed_courses on LOCKED_ACADEMIC
// 4. Appends an immutable before/after JSONB entry to audit_logs.
func (s *Service) TransitionGrade(
	ctx context.Context,
	tenantID, gradeID, actorID uuid.UUID,
	actorRole string,
	actorProdiID *uuid.UUID,
	clientIP string,
	req TransitionGradeRequest,
) (Grade, error) {
	var updated Grade
	targetStatus := strings.ToUpper(strings.TrimSpace(req.TargetStatus))
	role := strings.ToLower(strings.TrimSpace(actorRole))

	err := db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var (
			enrollmentID     uuid.UUID
			enrollmentStatus string
			studentID        uuid.UUID
			studentName      string
			studentNIM       *string
			courseID         uuid.UUID
			courseCode       string
			programStudyID   uuid.UUID
			lecturerID       uuid.UUID
			currentScore     *float64
			currentLetter    *string
			currentGP        *float64
			currentStatus    string
			currentReason    string
		)

		err := tx.QueryRow(ctx, `
			SELECT g.enrollment_id, e.status, e.student_id, COALESCE(stu.full_name, stu.email), stu.nim,
			       c.id, c.code, cv.program_study_id, cs.lecturer_id,
			       g.numeric_score::float8, g.letter_grade, g.grade_point::float8,
			       g.status, g.revision_reason
			FROM grades g
			JOIN enrollments e ON e.id = g.enrollment_id
			JOIN users stu ON stu.id = e.student_id
			JOIN class_sections cs ON cs.id = e.class_section_id
			JOIN courses c ON c.id = cs.course_id
			JOIN curriculum_versions cv ON cv.id = c.curriculum_version_id
			WHERE g.id = $1
			FOR UPDATE OF g
		`, gradeID).Scan(
			&enrollmentID, &enrollmentStatus, &studentID, &studentName, &studentNIM,
			&courseID, &courseCode, &programStudyID, &lecturerID,
			&currentScore, &currentLetter, &currentGP,
			&currentStatus, &currentReason,
		)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrGradeNotFound
			}
			return err
		}

		if enrollmentStatus != "APPROVED" {
			return ErrEnrollmentNotApproved
		}

		// ABAC enforcement.
		if role == "dosen" && lecturerID != actorID {
			return ErrForbiddenLecturer
		}
		if role == "admin_prodi" {
			if actorProdiID == nil || *actorProdiID == uuid.Nil || programStudyID != *actorProdiID {
				return ErrForbiddenProdi
			}
		}

		effectiveScore := currentScore
		if req.NumericScore != nil {
			v := round2(*req.NumericScore)
			effectiveScore = &v
		}

		if err := ValidateTransition(currentStatus, targetStatus, role, effectiveScore, req.RevisionReason); err != nil {
			return err
		}

		beforeSnap := gradeAuditSnapshot{
			Status:         currentStatus,
			NumericScore:   currentScore,
			LetterGrade:    currentLetter,
			GradePoint:     currentGP,
			RevisionReason: currentReason,
			CourseCode:     courseCode,
			StudentNIM:     studentNIM,
			StudentName:    studentName,
		}

		nextScore := currentScore
		nextLetter := currentLetter
		nextGP := currentGP
		nextReason := currentReason
		auditAction := "GRADE_TRANSITION"

		applyScore := func(sc float64) {
			rounded := round2(sc)
			letter, gp := ScoreToGrade(rounded)
			nextScore = &rounded
			nextLetter = &letter
			nextGP = &gp
		}

		switch {
		case currentStatus == StatusDraft && targetStatus == StatusDraft:
			if req.NumericScore != nil {
				applyScore(*req.NumericScore)
			}
			auditAction = "GRADE_SAVE_DRAFT"

		case currentStatus == StatusDraft && targetStatus == StatusSubmitted:
			if req.NumericScore != nil {
				applyScore(*req.NumericScore)
			}
			auditAction = "GRADE_SUBMITTED"

		case currentStatus == StatusSubmitted && targetStatus == StatusDraft:
			if r := strings.TrimSpace(req.RevisionReason); r != "" {
				nextReason = r
			}
			auditAction = "GRADE_RETURNED_TO_DRAFT"

		case currentStatus == StatusSubmitted && targetStatus == StatusApprovedProdi:
			auditAction = "GRADE_APPROVED_PRODI"

		case currentStatus == StatusApprovedProdi && targetStatus == StatusSubmitted:
			if r := strings.TrimSpace(req.RevisionReason); r != "" {
				nextReason = r
			}
			auditAction = "GRADE_RETURNED_TO_SUBMITTED"

		case currentStatus == StatusApprovedProdi && targetStatus == StatusLockedAcademic:
			auditAction = "GRADE_LOCKED_ACADEMIC"

		case currentStatus == StatusLockedAcademic && targetStatus == StatusGradeRevisionRequest:
			nextReason = strings.TrimSpace(req.RevisionReason)
			auditAction = "GRADE_REVISION_REQUESTED"

		case currentStatus == StatusGradeRevisionRequest && targetStatus == StatusLockedAcademic:
			if req.NumericScore != nil {
				applyScore(*req.NumericScore)
				if r := strings.TrimSpace(req.RevisionReason); r != "" {
					nextReason = r
				}
				auditAction = "GRADE_REVISION_APPROVED"
			} else {
				if r := strings.TrimSpace(req.RevisionReason); r != "" {
					nextReason = r
				}
				auditAction = "GRADE_REVISION_REJECTED"
			}
		}

		if _, err := tx.Exec(ctx, `
			UPDATE grades
			SET numeric_score = $1,
			    letter_grade = $2,
			    grade_point = $3,
			    status = $4,
			    revision_reason = $5,
			    updated_at = NOW()
			WHERE id = $6
		`, nextScore, nextLetter, nextGP, targetStatus, nextReason, gradeID); err != nil {
			return err
		}

		// Sync locked grades into student_completed_courses so DAG prerequisite validator unlocks follow-up courses.
		if targetStatus == StatusLockedAcademic {
			if nextGP != nil && *nextGP >= 1.00 {
				if _, err := tx.Exec(ctx, `
					INSERT INTO student_completed_courses (tenant_id, student_id, course_id, grade_point, completed_at)
					VALUES ($1, $2, $3, $4, NOW())
					ON CONFLICT (tenant_id, student_id, course_id)
					DO UPDATE SET grade_point = EXCLUDED.grade_point, completed_at = NOW()
				`, tenantID, studentID, courseID, *nextGP); err != nil {
					return err
				}
			} else {
				if _, err := tx.Exec(ctx, `
					DELETE FROM student_completed_courses
					WHERE student_id = $1 AND course_id = $2
				`, studentID, courseID); err != nil {
					return err
				}
			}
		}

		afterSnap := gradeAuditSnapshot{
			Status:         targetStatus,
			NumericScore:   nextScore,
			LetterGrade:    nextLetter,
			GradePoint:     nextGP,
			RevisionReason: nextReason,
			CourseCode:     courseCode,
			StudentNIM:     studentNIM,
			StudentName:    studentName,
		}

		beforeJSON, _ := json.Marshal(beforeSnap)
		afterJSON, _ := json.Marshal(afterSnap)

		var ipParam *string
		if parsedIP := normalizeIP(clientIP); parsedIP != "" {
			ipParam = &parsedIP
		}

		if _, err := tx.Exec(ctx, `
			INSERT INTO audit_logs (tenant_id, actor_id, entity_type, entity_id, action, before_state, after_state, ip_address)
			VALUES ($1, $2, 'grade', $3, $4, $5::jsonb, $6::jsonb, $7::inet)
		`, tenantID, actorID, gradeID, auditAction, string(beforeJSON), string(afterJSON), ipParam); err != nil {
			return err
		}

		updated, err = scanGradeRow(tx.QueryRow(ctx, baseGradeSelect+` WHERE g.id = $1`, gradeID))
		return err
	})

	return updated, err
}

func (s *Service) ListAuditLogs(ctx context.Context, tenantID uuid.UUID, entityType string, limit int) ([]AuditLog, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	items := []AuditLog{}
	err := db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		query := `
			SELECT al.id, al.tenant_id, al.actor_id,
			       COALESCE(u.full_name, u.email), u.email, u.role,
			       al.entity_type, al.entity_id, al.action,
			       al.before_state, al.after_state, host(al.ip_address), al.created_at
			FROM audit_logs al
			JOIN users u ON u.id = al.actor_id
		`
		var rows pgx.Rows
		var err error
		if et := strings.TrimSpace(entityType); et != "" {
			rows, err = tx.Query(ctx, query+` WHERE al.entity_type = $1 ORDER BY al.created_at DESC LIMIT $2`, et, limit)
		} else {
			rows, err = tx.Query(ctx, query+` ORDER BY al.created_at DESC LIMIT $1`, limit)
		}
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var a AuditLog
			var beforeRaw, afterRaw []byte
			if err := rows.Scan(
				&a.ID, &a.TenantID, &a.ActorID,
				&a.ActorName, &a.ActorEmail, &a.ActorRole,
				&a.EntityType, &a.EntityID, &a.Action,
				&beforeRaw, &afterRaw, &a.IPAddress, &a.CreatedAt,
			); err != nil {
				return err
			}
			if len(beforeRaw) > 0 {
				a.BeforeState = json.RawMessage(beforeRaw)
			}
			if len(afterRaw) > 0 {
				a.AfterState = json.RawMessage(afterRaw)
			}
			items = append(items, a)
		}
		return rows.Err()
	})
	return items, err
}

// RequestTranscriptGeneration creates a PROCESSING transcript_jobs record and enqueues an Asynq task.
func (s *Service) RequestTranscriptGeneration(ctx context.Context, tenantID, studentID uuid.UUID) (TranscriptJob, error) {
	if s.asynqClient == nil {
		return TranscriptJob{}, errors.New("asynq client not configured")
	}

	var job TranscriptJob
	err := db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var lockedCount int
		if err := tx.QueryRow(ctx, `
			SELECT count(*)
			FROM grades g
			JOIN enrollments e ON e.id = g.enrollment_id
			WHERE e.student_id = $1
			  AND e.status = 'APPROVED'
			  AND g.status = 'LOCKED_ACADEMIC'
		`, studentID).Scan(&lockedCount); err != nil {
			return err
		}
		if lockedCount == 0 {
			return ErrNoLockedGrades
		}

		return tx.QueryRow(ctx, `
			INSERT INTO transcript_jobs (tenant_id, student_id, status)
			VALUES ($1, $2, 'PROCESSING')
			RETURNING id, tenant_id, student_id, status, created_at
		`, tenantID, studentID).Scan(&job.ID, &job.TenantID, &job.StudentID, &job.Status, &job.CreatedAt)
	})
	if err != nil {
		return TranscriptJob{}, err
	}

	payloadBytes, err := json.Marshal(GenerateTranscriptTaskPayload{
		TenantID:  tenantID,
		JobID:     job.ID,
		StudentID: studentID,
	})
	if err != nil {
		return TranscriptJob{}, err
	}

	task := asynq.NewTask(TaskTypeGenerateTranscript, payloadBytes)
	if _, err := s.asynqClient.EnqueueContext(ctx, task, asynq.Queue("default"), asynq.MaxRetry(3)); err != nil {
		_ = s.markTranscriptFailed(ctx, tenantID, job.ID, "gagal mengantrekan job cetak PDF: "+err.Error())
		return TranscriptJob{}, fmt.Errorf("enqueue transcript task: %w", err)
	}

	return job, nil
}

// ProcessTranscriptJob is invoked by cmd/worker to build the canonical snapshot,
// sign it with the tenant's Ed25519 private key, render the QR-embedded PDF into
// the shared volume, and mark transcript_jobs as COMPLETED.
func (s *Service) ProcessTranscriptJob(ctx context.Context, tenantID, jobID, studentID uuid.UUID) error {
	var (
		canonical      CanonicalTranscript
		encPrivateKey  string
		canonicalBytes []byte
	)

	err := db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var (
			tenantCode  string
			tenantName  string
			studentName string
			studentNIM  *string
		)
		if err := tx.QueryRow(ctx, `
			SELECT code, name, encrypted_private_key
			FROM tenants
			WHERE id = $1
		`, tenantID).Scan(&tenantCode, &tenantName, &encPrivateKey); err != nil {
			return fmt.Errorf("load tenant key: %w", err)
		}

		if err := tx.QueryRow(ctx, `
			SELECT COALESCE(full_name, email), nim
			FROM users
			WHERE id = $1
		`, studentID).Scan(&studentName, &studentNIM); err != nil {
			return fmt.Errorf("load student profile: %w", err)
		}

		courses, err := loadLockedCourseGradesTx(ctx, tx, studentID)
		if err != nil {
			return err
		}
		if len(courses) == 0 {
			return ErrNoLockedGrades
		}

		nim := ""
		if studentNIM != nil {
			nim = *studentNIM
		}
		canonical = BuildCanonicalTranscript(tenantCode, tenantName, nim, studentName, courses)
		canonicalBytes, err = MarshalCanonicalTranscript(canonical)
		return err
	})
	if err != nil {
		_ = s.markTranscriptFailed(ctx, tenantID, jobID, err.Error())
		return err
	}

	privKey, err := crypto.DecryptTenantPrivateKey(encPrivateKey, s.encryptionSecret)
	if err != nil {
		_ = s.markTranscriptFailed(ctx, tenantID, jobID, "gagal mendekripsi kunci Ed25519 kampus")
		return fmt.Errorf("decrypt tenant private key: %w", err)
	}

	payloadHash, sigB64, err := crypto.SignCanonicalPayload(privKey, canonicalBytes)
	if err != nil {
		_ = s.markTranscriptFailed(ctx, tenantID, jobID, "gagal menandatangani transkrip Ed25519")
		return fmt.Errorf("sign canonical payload: %w", err)
	}

	verifyURL := s.buildVerifyURL(jobID, sigB64)
	issuedAt := time.Now().UTC()

	pdfBytes, err := RenderTranscriptPDF(TranscriptPDFInput{
		JobID:        jobID,
		Transcript:   canonical,
		PayloadHash:  payloadHash,
		SignatureB64: sigB64,
		VerifyURL:    verifyURL,
		IssuedAt:     issuedAt,
	})
	if err != nil {
		_ = s.markTranscriptFailed(ctx, tenantID, jobID, "gagal merender berkas PDF transkrip")
		return err
	}

	relPath := filepath.Join(tenantID.String(), jobID.String()+".pdf")
	fullPath := filepath.Join(s.storageDir, relPath)
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		_ = s.markTranscriptFailed(ctx, tenantID, jobID, "gagal membuat direktori penyimpanan PDF")
		return fmt.Errorf("mkdir transcript dir: %w", err)
	}

	tmpPath := fullPath + ".tmp"
	if err := os.WriteFile(tmpPath, pdfBytes, 0o644); err != nil {
		_ = s.markTranscriptFailed(ctx, tenantID, jobID, "gagal menulis berkas PDF transkrip")
		return fmt.Errorf("write transcript pdf: %w", err)
	}
	if err := os.Rename(tmpPath, fullPath); err != nil {
		_ = os.Remove(tmpPath)
		_ = s.markTranscriptFailed(ctx, tenantID, jobID, "gagal memfinalisasi berkas PDF transkrip")
		return fmt.Errorf("rename transcript pdf: %w", err)
	}

	err = db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		_, execErr := tx.Exec(ctx, `
			UPDATE transcript_jobs
			SET status = 'COMPLETED',
			    canonical_payload = $1::jsonb,
			    payload_hash = $2,
			    signature_ed25519 = $3,
			    file_path = $4,
			    error_message = '',
			    completed_at = $5
			WHERE id = $6
		`, string(canonicalBytes), payloadHash, sigB64, filepath.ToSlash(relPath), issuedAt, jobID)
		return execErr
	})
	if err != nil {
		return fmt.Errorf("update transcript job completed: %w", err)
	}
	return nil
}

func (s *Service) ListTranscripts(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string) ([]TranscriptJob, error) {
	items := []TranscriptJob{}
	role := strings.ToLower(strings.TrimSpace(actorRole))

	err := db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		query := `
			SELECT j.id, j.tenant_id, j.student_id,
			       COALESCE(u.full_name, u.email), u.nim,
			       j.status, j.canonical_payload, j.payload_hash,
			       j.signature_ed25519, j.file_path, j.error_message,
			       j.created_at, j.completed_at
			FROM transcript_jobs j
			JOIN users u ON u.id = j.student_id
		`
		var rows pgx.Rows
		var err error
		if role == "mahasiswa" {
			rows, err = tx.Query(ctx, query+` WHERE j.student_id = $1 ORDER BY j.created_at DESC LIMIT 30`, actorID)
		} else {
			rows, err = tx.Query(ctx, query+` ORDER BY j.created_at DESC LIMIT 50`)
		}
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var j TranscriptJob
			var payloadRaw []byte
			if err := rows.Scan(
				&j.ID, &j.TenantID, &j.StudentID,
				&j.StudentName, &j.StudentNIM,
				&j.Status, &payloadRaw, &j.PayloadHash,
				&j.SignatureEd25519, &j.FilePath, &j.ErrorMessage,
				&j.CreatedAt, &j.CompletedAt,
			); err != nil {
				return err
			}
			if len(payloadRaw) > 0 {
				var ct CanonicalTranscript
				if err := json.Unmarshal(payloadRaw, &ct); err == nil {
					j.CanonicalPayload = &ct
				}
			}
			if j.Status == TranscriptStatusCompleted && j.FilePath != nil && *j.FilePath != "" {
				j.HasPDF = true
			}
			if j.SignatureEd25519 != nil && *j.SignatureEd25519 != "" {
				j.VerifyURL = s.buildVerifyURL(j.ID, *j.SignatureEd25519)
			}
			items = append(items, j)
		}
		return rows.Err()
	})
	return items, err
}

// GetTranscriptFileForDownload validates ABAC ownership and returns the safe filesystem path + download filename.
func (s *Service) GetTranscriptFileForDownload(ctx context.Context, tenantID, jobID, actorID uuid.UUID, actorRole string) (string, string, error) {
	role := strings.ToLower(strings.TrimSpace(actorRole))
	var (
		studentID  uuid.UUID
		studentNIM *string
		status     string
		relPath    *string
	)

	err := db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			SELECT j.student_id, u.nim, j.status, j.file_path
			FROM transcript_jobs j
			JOIN users u ON u.id = j.student_id
			WHERE j.id = $1
		`, jobID).Scan(&studentID, &studentNIM, &status, &relPath)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrTranscriptNotFound
			}
			return err
		}
		return nil
	})
	if err != nil {
		return "", "", err
	}

	if role == "mahasiswa" && studentID != actorID {
		return "", "", ErrForbiddenTranscript
	}
	if status != TranscriptStatusCompleted || relPath == nil || strings.TrimSpace(*relPath) == "" {
		return "", "", ErrTranscriptNotReady
	}

	cleanRel := filepath.Clean(filepath.FromSlash(*relPath))
	if strings.HasPrefix(cleanRel, "..") || filepath.IsAbs(cleanRel) {
		return "", "", ErrTranscriptNotFound
	}
	fullPath := filepath.Join(s.storageDir, cleanRel)
	absBase, _ := filepath.Abs(s.storageDir)
	absFile, _ := filepath.Abs(fullPath)
	if !strings.HasPrefix(absFile, absBase+string(filepath.Separator)) {
		return "", "", ErrTranscriptNotFound
	}
	if _, err := os.Stat(absFile); err != nil {
		return "", "", ErrTranscriptNotReady
	}

	nimTag := "student"
	if studentNIM != nil && strings.TrimSpace(*studentNIM) != "" {
		nimTag = strings.TrimSpace(*studentNIM)
	}
	downloadName := fmt.Sprintf("Transkrip-%s-%s.pdf", nimTag, jobID.String()[:8])
	return absFile, downloadName, nil
}

// VerifyPublicTranscript performs Dual Public Verification without JWT:
// 1. Fetches public metadata via narrow SECURITY DEFINER function get_public_transcript_verification(UUID).
// 2. Check 1: Recomputes canonical SHA-256 of snapshot & verifies Ed25519 signature.
// 3. Check 2: Opens WithTenantTx(tenantID) to recompute canonical SHA-256 over live LOCKED_ACADEMIC grades.
func (s *Service) VerifyPublicTranscript(ctx context.Context, jobID uuid.UUID, querySig string) (PublicVerificationResult, error) {
	var (
		resJobID      uuid.UUID
		tenantID      uuid.UUID
		tenantCode    string
		tenantName    string
		pubKeyB64     string
		studentID     uuid.UUID
		jobStatus     string
		payloadRaw    []byte
		storedHash    *string
		storedSig     *string
		createdAt     time.Time
		completedAt   *time.Time
	)

	err := s.pool.QueryRow(ctx, `
		SELECT job_id, tenant_id, tenant_code, tenant_name, public_key_ed25519,
		       student_id, status, canonical_payload, payload_hash, signature_ed25519,
		       created_at, completed_at
		FROM get_public_transcript_verification($1)
	`, jobID).Scan(
		&resJobID, &tenantID, &tenantCode, &tenantName, &pubKeyB64,
		&studentID, &jobStatus, &payloadRaw, &storedHash, &storedSig,
		&createdAt, &completedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PublicVerificationResult{}, ErrTranscriptNotFound
		}
		return PublicVerificationResult{}, err
	}

	now := time.Now().UTC()
	result := PublicVerificationResult{
		JobID:            resJobID,
		TenantCode:       tenantCode,
		TenantName:       tenantName,
		PublicKeyEd25519: pubKeyB64,
		JobStatus:        jobStatus,
		IssuedAt:         completedAt,
		VerifiedAt:       now,
	}

	if jobStatus != TranscriptStatusCompleted || len(payloadRaw) == 0 || storedHash == nil || storedSig == nil {
		result.VerificationStatus = "PENDING"
		result.Message = "Dokumen transkrip masih diproses atau gagal dicetak."
		return result, nil
	}

	var snapshot CanonicalTranscript
	if err := json.Unmarshal(payloadRaw, &snapshot); err != nil {
		result.VerificationStatus = "INVALID_SIGNATURE"
		result.Message = "Payload kanonis transkrip rusak dan tidak dapat diparsing."
		return result, nil
	}
	snapshot = BuildCanonicalTranscript(snapshot.TenantCode, snapshot.TenantName, snapshot.NIM, snapshot.StudentName, snapshot.Courses)
	result.CanonicalPayload = &snapshot

	snapshotBytes, err := MarshalCanonicalTranscript(snapshot)
	if err != nil {
		return PublicVerificationResult{}, err
	}
	recomputedSnapshotHash := crypto.HashCanonicalPayload(snapshotBytes)
	result.SnapshotPayloadHash = recomputedSnapshotHash

	sigToVerify := strings.TrimSpace(querySig)
	if sigToVerify == "" {
		sigToVerify = *storedSig
	}
	result.SignatureUsed = sigToVerify

	// Check 1: Cryptographic Ed25519 verification against recomputed snapshot hash & stored hash match.
	hashConsistent := recomputedSnapshotHash == *storedHash
	sigOK, _ := crypto.VerifyCanonicalHash(pubKeyB64, recomputedSnapshotHash, sigToVerify)
	result.SignatureValid = hashConsistent && sigOK

	// Check 2: Live Database Tamper Detection inside RLS-scoped WithTenantTx.
	var liveTranscript CanonicalTranscript
	var liveHash string
	err = db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		var studentName string
		var studentNIM *string
		if err := tx.QueryRow(ctx, `SELECT COALESCE(full_name, email), nim FROM users WHERE id = $1`, studentID).Scan(&studentName, &studentNIM); err != nil {
			return err
		}
		liveCourses, err := loadLockedCourseGradesTx(ctx, tx, studentID)
		if err != nil {
			return err
		}
		nim := ""
		if studentNIM != nil {
			nim = *studentNIM
		}
		liveTranscript = BuildCanonicalTranscript(tenantCode, tenantName, nim, studentName, liveCourses)
		liveBytes, err := MarshalCanonicalTranscript(liveTranscript)
		if err != nil {
			return err
		}
		liveHash = crypto.HashCanonicalPayload(liveBytes)
		return nil
	})
	if err != nil {
		return PublicVerificationResult{}, fmt.Errorf("live tamper check: %w", err)
	}

	result.LivePayloadHash = liveHash
	result.LivePayload = &liveTranscript
	result.LiveIntegrityMatch = (liveHash == recomputedSnapshotHash)

	switch {
	case !result.SignatureValid:
		result.VerificationStatus = "INVALID_SIGNATURE"
		result.Message = "Tanda tangan digital Ed25519 TIDAK SAH atau parameter signature/payload telah dimodifikasi."
	case !result.LiveIntegrityMatch:
		result.VerificationStatus = "TAMPERED_OR_OUTDATED"
		result.Message = "PERINGATAN INTEGRITAS: Tanda tangan snapshot sah, tetapi data nilai LOCKED_ACADEMIC di database saat ini berbeda dari snapshot yang ditandatangani (indikasi manipulasi nilai atau revisi pasca-cetak)."
	default:
		result.VerificationStatus = "VALID"
		result.Message = "Transkrip ASLI & TERVERIFIKASI: Tanda tangan Ed25519 valid dan 100% cocok dengan data nilai terkunci di database institusi."
	}

	return result, nil
}

func loadLockedCourseGradesTx(ctx context.Context, tx pgx.Tx, studentID uuid.UUID) ([]CanonicalCourseGrade, error) {
	rows, err := tx.Query(ctx, `
		SELECT c.code, c.name, c.credits,
		       COALESCE(g.letter_grade, 'E'),
		       COALESCE(g.grade_point::float8, 0.0)
		FROM grades g
		JOIN enrollments e ON e.id = g.enrollment_id
		JOIN class_sections cs ON cs.id = e.class_section_id
		JOIN courses c ON c.id = cs.course_id
		WHERE e.student_id = $1
		  AND e.status = 'APPROVED'
		  AND g.status = 'LOCKED_ACADEMIC'
		ORDER BY c.code ASC, c.name ASC
	`, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	courses := []CanonicalCourseGrade{}
	for rows.Next() {
		var cg CanonicalCourseGrade
		if err := rows.Scan(&cg.CourseCode, &cg.CourseName, &cg.Credits, &cg.LetterGrade, &cg.GradePoint); err != nil {
			return nil, err
		}
		courses = append(courses, cg)
	}
	return courses, rows.Err()
}

func (s *Service) markTranscriptFailed(ctx context.Context, tenantID, jobID uuid.UUID, errMsg string) error {
	return db.WithTenantTx(ctx, s.pool, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			UPDATE transcript_jobs
			SET status = 'FAILED', error_message = $1
			WHERE id = $2
		`, errMsg, jobID)
		return err
	})
}

func (s *Service) buildVerifyURL(jobID uuid.UUID, sigB64 string) string {
	return fmt.Sprintf("%s/verify/%s?sig=%s", s.appPublicURL, jobID.String(), url.QueryEscape(sigB64))
}

func normalizeIP(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if idx := strings.Index(trimmed, ","); idx >= 0 {
		trimmed = strings.TrimSpace(trimmed[:idx])
	}
	if host, _, err := net.SplitHostPort(trimmed); err == nil {
		trimmed = host
	}
	if ip := net.ParseIP(trimmed); ip != nil {
		return ip.String()
	}
	return ""
}
