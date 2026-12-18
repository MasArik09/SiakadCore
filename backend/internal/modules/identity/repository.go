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
			SELECT id, tenant_id, email, full_name, password_hash, role, program_study_id, advisor_id, created_at
			FROM users
			WHERE lower(email) = lower($1)
			LIMIT 1
		`, email).Scan(
			&u.ID, &u.TenantID, &u.Email, &u.FullName, &u.PasswordHash,
			&u.Role, &u.ProgramStudyID, &u.AdvisorID, &u.CreatedAt,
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
			SELECT id, tenant_id, email, full_name, password_hash, role, program_study_id, advisor_id, created_at
			FROM users
			WHERE id = $1
			LIMIT 1
		`, userID).Scan(
			&u.ID, &u.TenantID, &u.Email, &u.FullName, &u.PasswordHash,
			&u.Role, &u.ProgramStudyID, &u.AdvisorID, &u.CreatedAt,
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
			SELECT id, tenant_id, email, full_name, password_hash, role, program_study_id, advisor_id, created_at
			FROM users
			WHERE role = $1
			ORDER BY created_at ASC, email ASC
			LIMIT 1
		`, role).Scan(
			&u.ID, &u.TenantID, &u.Email, &u.FullName, &u.PasswordHash,
			&u.Role, &u.ProgramStudyID, &u.AdvisorID, &u.CreatedAt,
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
func (r *Repository) ListAll(ctx context.Context, tenantID uuid.UUID) ([]User, error) {
	var users []User
	err := db.WithTenantTx(ctx, r.pool, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id, tenant_id, email, full_name, role, program_study_id, advisor_id, created_at
			FROM users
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
		`)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var u User
			if err := rows.Scan(
				&u.ID, &u.TenantID, &u.Email, &u.FullName,
				&u.Role, &u.ProgramStudyID, &u.AdvisorID, &u.CreatedAt,
			); err != nil {
				return err
			}
			users = append(users, u)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	if users == nil {
		users = []User{}
	}
	return users, nil
}
