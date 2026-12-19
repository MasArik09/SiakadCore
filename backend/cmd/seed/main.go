package main

import (
	"context"
	"log"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/siakadcore/backend/internal/modules/billing"
	"github.com/siakadcore/backend/internal/modules/enrollment"
	"github.com/siakadcore/backend/internal/platform/auth"
	"github.com/siakadcore/backend/internal/platform/config"
	"github.com/siakadcore/backend/internal/platform/crypto"
	"github.com/siakadcore/backend/internal/platform/db"
	platformredis "github.com/siakadcore/backend/internal/platform/redis"
)

const defaultDemoPassword = "Password123!"

var (
	ProdiIF   = uuid.MustParse("11111111-1111-4111-8111-111111111101")
	ProdiSI   = uuid.MustParse("22222222-2222-4222-8222-222222222201")
	TermA     = uuid.MustParse("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaa2026")
	TermAPrev = uuid.MustParse("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaa2025")
	TermB     = uuid.MustParse("bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbb2026")
	TermBPrev = uuid.MustParse("bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbb2025")
)

type seedUser struct {
	Email          string
	FullName       string
	Role           string
	ProgramStudyID *uuid.UUID
	AdvisorEmail   string
	NIM            *string
	LastIPS        *float64
}

type seedCourse struct {
	Code    string
	Name    string
	Credits int
}

type seedPrereq struct {
	CourseCode string
	PrereqCode string
	MinGP      float64
}

type seedClass struct {
	CourseCode  string
	SectionCode string
	DayOfWeek   int16
	StartTime   string
	EndTime     string
	Quota       int
}

type seedLockedGrade struct {
	CourseCode   string
	SectionCode  string
	NumericScore float64
	LetterGrade  string
	GradePoint   float64
}

type seedCampus struct {
	Code            string
	Name            string
	ProgramStudyID  uuid.UUID
	CurriculumName  string
	TermID          uuid.UUID
	TermCode        string
	TermName        string
	PrevTermID      uuid.UUID
	PrevTermCode    string
	PrevTermName    string
	TuitionAmount   int64
	Users           []seedUser
	Courses         []seedCourse
	Prerequisites   []seedPrereq
	Classes         []seedClass
	Completed       map[string]float64 // course_code -> grade_point for demo mahasiswa
	HistoricalGrade seedLockedGrade
}

func strPtr(v string) *string    { return &v }
func floatPtr(v float64) *float64 { return &v }

func main() {
	cfg := config.Load()
	ctx := context.Background()

	pool, err := db.NewPool(ctx, cfg.DatabaseAdminURL)
	if err != nil {
		log.Fatalf("seed failed to connect to postgres (admin): %v", err)
	}
	defer pool.Close()

	var gatekeeper *enrollment.QuotaGatekeeper
	if cfg.RedisAddr != "" {
		if rc, rErr := platformredis.NewClient(ctx, cfg.RedisAddr); rErr == nil {
			defer func() { _ = rc.Close() }()
			gatekeeper = enrollment.NewQuotaGatekeeper(rc)
		} else {
			log.Printf("warn: redis unavailable during seed (%v); skipping redis quota sync", rErr)
		}
	}

	paymentProvider := billing.NewMockPaymentProvider(cfg.PaymentWebhookSecret)

	passwordHash, err := auth.HashPassword(defaultDemoPassword)
	if err != nil {
		log.Fatalf("hash demo password: %v", err)
	}

	campuses := []seedCampus{
		{
			Code:           "kampus-a",
			Name:           "Universitas Nusantara (Kampus A)",
			ProgramStudyID: ProdiIF,
			CurriculumName: "Kurikulum 2026 — Teknik Informatika",
			TermID:         TermA,
			TermCode:       "2026-GANJIL",
			TermName:       "Semester Ganjil 2026/2027",
			PrevTermID:     TermAPrev,
			PrevTermCode:   "2025-GENAP",
			PrevTermName:   "Semester Genap 2025/2026",
			TuitionAmount:  4500000,
			Users: []seedUser{
				{Email: "admin@kampus-a.ac.id", FullName: "Raka Pratama", Role: "admin_kampus"},
				{Email: "prodi.if@kampus-a.ac.id", FullName: "Dr. Nabila Kusuma", Role: "admin_prodi", ProgramStudyID: &ProdiIF},
				{Email: "dosen.wali@kampus-a.ac.id", FullName: "Prof. Hendra Wijaya", Role: "dosen", ProgramStudyID: &ProdiIF},
				{Email: "mahasiswa@kampus-a.ac.id", FullName: "Alya Putri Santoso", Role: "mahasiswa", ProgramStudyID: &ProdiIF, AdvisorEmail: "dosen.wali@kampus-a.ac.id", NIM: strPtr("2026101001"), LastIPS: floatPtr(3.50)},
			},
			Courses: []seedCourse{
				{Code: "IF101", Name: "Algoritma & Pemrograman", Credits: 3},
				{Code: "IF201", Name: "Struktur Data", Credits: 3},
				{Code: "IF202", Name: "Basis Data", Credits: 3},
				{Code: "IF203", Name: "Jaringan Komputer", Credits: 3},
				{Code: "IF204", Name: "Rekayasa Perangkat Lunak", Credits: 3},
				{Code: "IF301", Name: "Sistem Terdistribusi", Credits: 3},
			},
			Prerequisites: []seedPrereq{
				{CourseCode: "IF201", PrereqCode: "IF101", MinGP: 2.00},
				{CourseCode: "IF202", PrereqCode: "IF101", MinGP: 2.00},
				{CourseCode: "IF301", PrereqCode: "IF201", MinGP: 2.00},
			},
			Classes: []seedClass{
				{CourseCode: "IF201", SectionCode: "IF-A", DayOfWeek: 1, StartTime: "08:00", EndTime: "10:00", Quota: 40},
				{CourseCode: "IF203", SectionCode: "IF-A", DayOfWeek: 1, StartTime: "09:00", EndTime: "11:00", Quota: 35}, // intentional overlap with IF201
				{CourseCode: "IF202", SectionCode: "IF-A", DayOfWeek: 1, StartTime: "10:00", EndTime: "12:00", Quota: 40},
				{CourseCode: "IF204", SectionCode: "IF-A", DayOfWeek: 2, StartTime: "10:00", EndTime: "12:00", Quota: 30},
				{CourseCode: "IF301", SectionCode: "IF-A", DayOfWeek: 3, StartTime: "13:00", EndTime: "15:00", Quota: 25}, // blocked until IF201 passed
			},
			Completed: map[string]float64{
				"IF101": 3.50,
			},
			HistoricalGrade: seedLockedGrade{
				CourseCode:   "IF101",
				SectionCode:  "IF-A",
				NumericScore: 78.00,
				LetterGrade:  "B+",
				GradePoint:   3.50,
			},
		},
		{
			Code:           "kampus-b",
			Name:           "Institut Teknologi Merdeka (Kampus B)",
			ProgramStudyID: ProdiSI,
			CurriculumName: "Kurikulum 2026 — Sistem Informasi",
			TermID:         TermB,
			TermCode:       "2026-GANJIL",
			TermName:       "Semester Ganjil 2026/2027",
			PrevTermID:     TermBPrev,
			PrevTermCode:   "2025-GENAP",
			PrevTermName:   "Semester Genap 2025/2026",
			TuitionAmount:  5250000,
			Users: []seedUser{
				{Email: "admin@kampus-b.ac.id", FullName: "Bima Mahendra", Role: "admin_kampus"},
				{Email: "prodi.si@kampus-b.ac.id", FullName: "Dr. Sinta Maharani", Role: "admin_prodi", ProgramStudyID: &ProdiSI},
				{Email: "dosen.wali@kampus-b.ac.id", FullName: "Ir. Dimas Nugroho, M.T.", Role: "dosen", ProgramStudyID: &ProdiSI},
				{Email: "mahasiswa@kampus-b.ac.id", FullName: "Farhan Akbar Hakim", Role: "mahasiswa", ProgramStudyID: &ProdiSI, AdvisorEmail: "dosen.wali@kampus-b.ac.id", NIM: strPtr("2026201001"), LastIPS: floatPtr(3.75)},
			},
			Courses: []seedCourse{
				{Code: "SI101", Name: "Pengantar Sistem Informasi", Credits: 3},
				{Code: "SI201", Name: "Analisis & Desain Sistem", Credits: 3},
				{Code: "SI202", Name: "Manajemen Basis Data", Credits: 3},
				{Code: "SI301", Name: "Arsitektur Enterprise", Credits: 3},
			},
			Prerequisites: []seedPrereq{
				{CourseCode: "SI201", PrereqCode: "SI101", MinGP: 2.00},
				{CourseCode: "SI202", PrereqCode: "SI101", MinGP: 2.00},
				{CourseCode: "SI301", PrereqCode: "SI201", MinGP: 2.00},
			},
			Classes: []seedClass{
				{CourseCode: "SI201", SectionCode: "SI-A", DayOfWeek: 1, StartTime: "08:00", EndTime: "10:00", Quota: 40},
				{CourseCode: "SI202", SectionCode: "SI-A", DayOfWeek: 2, StartTime: "08:00", EndTime: "10:00", Quota: 40},
				{CourseCode: "SI301", SectionCode: "SI-A", DayOfWeek: 4, StartTime: "13:00", EndTime: "15:00", Quota: 30},
			},
			Completed: map[string]float64{
				"SI101": 3.75,
			},
			HistoricalGrade: seedLockedGrade{
				CourseCode:   "SI101",
				SectionCode:  "SI-A",
				NumericScore: 82.00,
				LetterGrade:  "A-",
				GradePoint:   3.75,
			},
		},
	}

	for _, campus := range campuses {
		tenantID, err := upsertTenant(ctx, pool, campus.Code, campus.Name, cfg.TenantKeyEncryptionSecret)
		if err != nil {
			log.Fatalf("seed tenant %s: %v", campus.Code, err)
		}

		userIDsByEmail := make(map[string]uuid.UUID, len(campus.Users))
		var adminID, lecturerID, studentID uuid.UUID
		for _, u := range campus.Users {
			var advisorID *uuid.UUID
			if u.AdvisorEmail != "" {
				if id, ok := userIDsByEmail[u.AdvisorEmail]; ok {
					advisorID = &id
				}
			}
			uid, err := upsertUser(ctx, pool, tenantID, u, passwordHash, advisorID)
			if err != nil {
				log.Fatalf("seed user %s: %v", u.Email, err)
			}
			userIDsByEmail[u.Email] = uid
			if u.Role == "admin_kampus" {
				adminID = uid
			}
			if u.Role == "dosen" {
				lecturerID = uid
			}
			if u.Role == "mahasiswa" {
				studentID = uid
			}
		}

		if err := upsertAcademicTerm(ctx, pool, tenantID, campus.PrevTermID, campus.PrevTermCode, campus.PrevTermName, false); err != nil {
			log.Fatalf("seed prev academic term %s: %v", campus.Code, err)
		}
		if err := upsertAcademicTerm(ctx, pool, tenantID, campus.TermID, campus.TermCode, campus.TermName, true); err != nil {
			log.Fatalf("seed academic term %s: %v", campus.Code, err)
		}

		curriculumID, err := upsertCurriculum(ctx, pool, tenantID, campus.ProgramStudyID, campus.CurriculumName)
		if err != nil {
			log.Fatalf("seed curriculum %s: %v", campus.Code, err)
		}

		if studentID != uuid.Nil {
			if _, err := pool.Exec(ctx, `UPDATE users SET curriculum_version_id = $1 WHERE id = $2`, curriculumID, studentID); err != nil {
				log.Fatalf("bind student curriculum %s: %v", campus.Code, err)
			}
			if err := ensureDemoUnpaidInvoice(ctx, pool, paymentProvider, tenantID, studentID, campus.TermID, campus.TuitionAmount); err != nil {
				log.Fatalf("seed demo tuition invoice %s: %v", campus.Code, err)
			}
		}

		courseIDs := make(map[string]uuid.UUID, len(campus.Courses))
		for _, c := range campus.Courses {
			cid, err := upsertCourse(ctx, pool, tenantID, curriculumID, c)
			if err != nil {
				log.Fatalf("seed course %s: %v", c.Code, err)
			}
			courseIDs[c.Code] = cid
		}

		for _, pr := range campus.Prerequisites {
			if _, err := pool.Exec(ctx, `
				INSERT INTO course_prerequisites (tenant_id, course_id, prerequisite_course_id, min_grade_point)
				VALUES ($1, $2, $3, $4)
				ON CONFLICT (tenant_id, course_id, prerequisite_course_id) DO NOTHING
			`, tenantID, courseIDs[pr.CourseCode], courseIDs[pr.PrereqCode], pr.MinGP); err != nil {
				log.Fatalf("seed prereq %s -> %s: %v", pr.PrereqCode, pr.CourseCode, err)
			}
		}

		for code, gp := range campus.Completed {
			if _, err := pool.Exec(ctx, `
				INSERT INTO student_completed_courses (tenant_id, student_id, course_id, grade_point)
				VALUES ($1, $2, $3, $4)
				ON CONFLICT (tenant_id, student_id, course_id) DO UPDATE SET grade_point = EXCLUDED.grade_point
			`, tenantID, studentID, courseIDs[code], gp); err != nil {
				log.Fatalf("seed completed course %s: %v", code, err)
			}
		}

		for _, cl := range campus.Classes {
			classID, remaining, err := upsertClass(ctx, pool, tenantID, campus.TermID, courseIDs[cl.CourseCode], lecturerID, cl)
			if err != nil {
				log.Fatalf("seed class %s-%s: %v", cl.CourseCode, cl.SectionCode, err)
			}
			if gatekeeper != nil {
				_ = gatekeeper.SetClassQuota(ctx, tenantID, classID, remaining)
			}
		}

		if studentID != uuid.Nil && lecturerID != uuid.Nil && adminID != uuid.Nil && campus.HistoricalGrade.CourseCode != "" {
			if err := ensureHistoricalLockedGrade(
				ctx, pool, tenantID, campus.PrevTermID,
				courseIDs[campus.HistoricalGrade.CourseCode], lecturerID, studentID, adminID, campus.HistoricalGrade,
			); err != nil {
				log.Fatalf("seed historical locked grade %s: %v", campus.Code, err)
			}
		}

		log.Printf("seeded tenant %s (%s): %d users, %d courses, %d classes",
			campus.Code, tenantID, len(campus.Users), len(campus.Courses), len(campus.Classes))
	}

	log.Printf("seeding complete (default demo password: %s)", defaultDemoPassword)
}

func upsertTenant(ctx context.Context, pool *pgxpool.Pool, code, name, encSecret string) (uuid.UUID, error) {
	pubKey, encPrivKey, err := crypto.GenerateTenantKeyPair(encSecret)
	if err != nil {
		return uuid.Nil, err
	}
	var id uuid.UUID
	err = pool.QueryRow(ctx, `
		INSERT INTO tenants (code, name, public_key_ed25519, encrypted_private_key, is_active)
		VALUES ($1, $2, $3, $4, TRUE)
		ON CONFLICT (code) DO UPDATE SET name = EXCLUDED.name, is_active = TRUE
		RETURNING id
	`, code, name, pubKey, encPrivKey).Scan(&id)
	return id, err
}

func upsertUser(ctx context.Context, pool *pgxpool.Pool, tenantID uuid.UUID, u seedUser, passwordHash string, advisorID *uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := pool.QueryRow(ctx, `
		INSERT INTO users (tenant_id, email, full_name, password_hash, role, program_study_id, advisor_id, nim, last_ips)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (tenant_id, email) DO UPDATE
		SET full_name = EXCLUDED.full_name,
		    role = EXCLUDED.role,
		    program_study_id = EXCLUDED.program_study_id,
		    advisor_id = EXCLUDED.advisor_id,
		    nim = EXCLUDED.nim,
		    last_ips = EXCLUDED.last_ips
		RETURNING id
	`, tenantID, u.Email, u.FullName, passwordHash, u.Role, u.ProgramStudyID, advisorID, u.NIM, u.LastIPS).Scan(&id)
	return id, err
}

func ensureDemoUnpaidInvoice(ctx context.Context, pool *pgxpool.Pool, provider billing.PaymentProvider, tenantID, studentID, termID uuid.UUID, amount int64) error {
	var exists bool
	if err := pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM invoices
			WHERE tenant_id = $1 AND student_id = $2 AND term_id = $3 AND status <> 'CANCELLED'
		)
	`, tenantID, studentID, termID).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return nil
	}

	invoiceID := uuid.New()
	provRes, err := provider.CreateInvoice(ctx, billing.ProviderInvoiceInput{
		TenantID:  tenantID,
		InvoiceID: invoiceID,
		StudentID: studentID,
		Amount:    amount,
		ExpiresAt: time.Now().UTC().Add(72 * time.Hour),
	})
	if err != nil {
		return err
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO invoices (id, tenant_id, student_id, term_id, total_amount, status, provider_va_number, expires_at, version)
		VALUES ($1, $2, $3, $4, $5, 'UNPAID', $6, $7, 1)
	`, invoiceID, tenantID, studentID, termID, amount, provRes.VANumber, provRes.ExpiresAt); err != nil {
		return err
	}

	_, err = pool.Exec(ctx, `
		INSERT INTO ledger_entries (tenant_id, invoice_id, student_id, entry_type, amount, description)
		VALUES ($1, $2, $3, 'DEBIT', $4, 'Tagihan UKT Semester Ganjil 2026/2027 (Default Demo UNPAID)')
	`, tenantID, invoiceID, studentID, amount)
	return err
}

func upsertAcademicTerm(ctx context.Context, pool *pgxpool.Pool, tenantID, termID uuid.UUID, code, name string, isActive bool) error {
	_, err := pool.Exec(ctx, `
		INSERT INTO academic_terms (id, tenant_id, code, name, is_active)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (tenant_id, code) DO UPDATE
		SET name = EXCLUDED.name, is_active = EXCLUDED.is_active
	`, termID, tenantID, code, name, isActive)
	return err
}

func ensureHistoricalLockedGrade(
	ctx context.Context,
	pool *pgxpool.Pool,
	tenantID, prevTermID, courseID, lecturerID, studentID, adminID uuid.UUID,
	hg seedLockedGrade,
) error {
	var classID uuid.UUID
	if err := pool.QueryRow(ctx, `
		INSERT INTO class_sections (tenant_id, term_id, course_id, lecturer_id, section_code, day_of_week, start_time, end_time, quota, enrolled_count)
		VALUES ($1, $2, $3, $4, $5, 1, '08:00'::time, '10:00'::time, 40, 1)
		ON CONFLICT (tenant_id, term_id, course_id, section_code) DO UPDATE
		SET lecturer_id = EXCLUDED.lecturer_id
		RETURNING id
	`, tenantID, prevTermID, courseID, lecturerID, hg.SectionCode).Scan(&classID); err != nil {
		return err
	}

	var enrollmentID uuid.UUID
	err := pool.QueryRow(ctx, `
		SELECT id FROM enrollments
		WHERE tenant_id = $1 AND student_id = $2 AND class_section_id = $3 AND status <> 'DROPPED'
		LIMIT 1
	`, tenantID, studentID, classID).Scan(&enrollmentID)
	if err != nil {
		if err := pool.QueryRow(ctx, `
			INSERT INTO enrollments (tenant_id, student_id, class_section_id, term_id, status)
			VALUES ($1, $2, $3, $4, 'APPROVED')
			RETURNING id
		`, tenantID, studentID, classID, prevTermID).Scan(&enrollmentID); err != nil {
			return err
		}
	}

	var gradeID uuid.UUID
	var gradeExists bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM grades WHERE enrollment_id = $1)`, enrollmentID).Scan(&gradeExists); err != nil {
		return err
	}
	if gradeExists {
		return nil
	}

	if err := pool.QueryRow(ctx, `
		INSERT INTO grades (tenant_id, enrollment_id, numeric_score, letter_grade, grade_point, status)
		VALUES ($1, $2, $3, $4, $5, 'LOCKED_ACADEMIC')
		RETURNING id
	`, tenantID, enrollmentID, hg.NumericScore, hg.LetterGrade, hg.GradePoint).Scan(&gradeID); err != nil {
		return err
	}

	_, err = pool.Exec(ctx, `
		INSERT INTO audit_logs (tenant_id, actor_id, entity_type, entity_id, action, before_state, after_state)
		VALUES (
			$1, $2, 'grade', $3, 'GRADE_LOCKED_ACADEMIC',
			jsonb_build_object('status', 'APPROVED_PRODI', 'course_code', $4::text),
			jsonb_build_object('status', 'LOCKED_ACADEMIC', 'course_code', $4::text, 'numeric_score', $5::numeric, 'letter_grade', $6::text, 'grade_point', $7::numeric)
		)
	`, tenantID, adminID, gradeID, hg.CourseCode, hg.NumericScore, hg.LetterGrade, hg.GradePoint)
	return err
}

func upsertCurriculum(ctx context.Context, pool *pgxpool.Pool, tenantID, prodiID uuid.UUID, name string) (uuid.UUID, error) {
	var id uuid.UUID
	err := pool.QueryRow(ctx, `
		INSERT INTO curriculum_versions (tenant_id, program_study_id, name, is_active)
		VALUES ($1, $2, $3, TRUE)
		ON CONFLICT (tenant_id, program_study_id, name) DO UPDATE SET is_active = TRUE
		RETURNING id
	`, tenantID, prodiID, name).Scan(&id)
	return id, err
}

func upsertCourse(ctx context.Context, pool *pgxpool.Pool, tenantID, curriculumID uuid.UUID, c seedCourse) (uuid.UUID, error) {
	var id uuid.UUID
	err := pool.QueryRow(ctx, `
		INSERT INTO courses (tenant_id, curriculum_version_id, code, name, credits)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (tenant_id, curriculum_version_id, code) DO UPDATE
		SET name = EXCLUDED.name, credits = EXCLUDED.credits
		RETURNING id
	`, tenantID, curriculumID, c.Code, c.Name, c.Credits).Scan(&id)
	return id, err
}

func upsertClass(ctx context.Context, pool *pgxpool.Pool, tenantID, termID, courseID, lecturerID uuid.UUID, cl seedClass) (uuid.UUID, int, error) {
	var id uuid.UUID
	var remaining int
	err := pool.QueryRow(ctx, `
		INSERT INTO class_sections (tenant_id, term_id, course_id, lecturer_id, section_code, day_of_week, start_time, end_time, quota)
		VALUES ($1, $2, $3, $4, $5, $6, $7::time, $8::time, $9)
		ON CONFLICT (tenant_id, term_id, course_id, section_code) DO UPDATE
		SET day_of_week = EXCLUDED.day_of_week,
		    start_time = EXCLUDED.start_time,
		    end_time = EXCLUDED.end_time
		RETURNING id, (quota - enrolled_count)
	`, tenantID, termID, courseID, lecturerID, cl.SectionCode, cl.DayOfWeek, cl.StartTime, cl.EndTime, cl.Quota).Scan(&id, &remaining)
	return id, remaining, err
}
