package identity

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/siakadcore/backend/internal/platform/db"
)

var ErrUserNotFound = errors.New("user not found")

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) FindByEmail(ctx context.Context, tenantID uuid.UUID, email string) (User, error) {
	var u User
	err := db.WithTenantTx(ctx, r.pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT id, tenant_id, email, full_name, password_hash, role, program_study_id, advisor_id,
			       nim, curriculum_version_id, last_ips::float8, created_at
			FROM users
			WHERE lower(email) = lower($1)
			LIMIT 1
		`, email).Scan(
			&u.ID, &u.TenantID, &u.Email, &u.FullName, &u.PasswordHash,
			&u.Role, &u.ProgramStudyID, &u.AdvisorID,
			&u.NIM, &u.CurriculumVersionID, &u.LastIPS, &u.CreatedAt,
		)
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, ErrUserNotFound
		}
		return User{}, err
	}
	return u, nil
}

func (r *Repository) FindByID(ctx context.Context, tenantID, userID uuid.UUID) (User, error) {
	var u User
	err := db.WithTenantTx(ctx, r.pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT id, tenant_id, email, full_name, password_hash, role, program_study_id, advisor_id,
			       nim, curriculum_version_id, last_ips::float8, created_at
			FROM users
			WHERE id = $1
			LIMIT 1
		`, userID).Scan(
			&u.ID, &u.TenantID, &u.Email, &u.FullName, &u.PasswordHash,
			&u.Role, &u.ProgramStudyID, &u.AdvisorID,
			&u.NIM, &u.CurriculumVersionID, &u.LastIPS, &u.CreatedAt,
		)
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, ErrUserNotFound
		}
		return User{}, err
	}
	return u, nil
}

func (r *Repository) FindFirstByRole(ctx context.Context, tenantID uuid.UUID, role string) (User, error) {
	var u User
	err := db.WithTenantTx(ctx, r.pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT id, tenant_id, email, full_name, password_hash, role, program_study_id, advisor_id,
			       nim, curriculum_version_id, last_ips::float8, created_at
			FROM users
			WHERE role = $1
			ORDER BY created_at ASC, email ASC
			LIMIT 1
		`, role).Scan(
			&u.ID, &u.TenantID, &u.Email, &u.FullName, &u.PasswordHash,
			&u.Role, &u.ProgramStudyID, &u.AdvisorID,
			&u.NIM, &u.CurriculumVersionID, &u.LastIPS, &u.CreatedAt,
		)
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return User{}, ErrUserNotFound
		}
		return User{}, err
	}
	return u, nil
}

// ListAll intentionally omits WHERE tenant_id; isolation is enforced exclusively
// by PostgreSQL Row-Level Security via db.WithTenantTx.
// Results are capped at 50 rows so seeding 500+ loadtest users does not bloat the dashboard.
func (r *Repository) ListAll(ctx context.Context, tenantID uuid.UUID) ([]User, int, error) {
	var users []User
	var total int
	err := db.WithTenantTx(ctx, r.pool, tenantID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&total); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `
			SELECT id, tenant_id, email, full_name, role, program_study_id, advisor_id,
			       nim, curriculum_version_id, last_ips::float8, created_at
			FROM users
			WHERE email NOT LIKE 'loadtest-%'
			ORDER BY
				CASE role
					WHEN 'super_admin' THEN 0
					WHEN 'admin_kampus' THEN 1
					WHEN 'admin_prodi' THEN 2
					WHEN 'dosen' THEN 3
					WHEN 'mahasiswa' THEN 4
					ELSE 5
				END,
				email ASC
			LIMIT 50
		`)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var u User
			if err := rows.Scan(
				&u.ID, &u.TenantID, &u.Email, &u.FullName,
				&u.Role, &u.ProgramStudyID, &u.AdvisorID,
				&u.NIM, &u.CurriculumVersionID, &u.LastIPS, &u.CreatedAt,
			); err != nil {
				return err
			}
			users = append(users, u)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, 0, err
	}
	if users == nil {
		users = []User{}
	}
	return users, total, nil
}
