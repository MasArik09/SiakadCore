package tenant

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/siakadcore/backend/internal/platform/db"
)

var ErrNotFound = errors.New("tenant not found")

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// LookupByCode resolves public tenant metadata via the SECURITY DEFINER helper
// so pre-auth flows (login, demo-switch) do not need direct unrestricted access to tenants.
func (r *Repository) LookupByCode(ctx context.Context, code string) (PublicInfo, error) {
	var info PublicInfo
	err := r.pool.QueryRow(ctx, `SELECT id, code, name, is_active FROM lookup_tenant_by_code($1)`, code).
		Scan(&info.ID, &info.Code, &info.Name, &info.IsActive)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PublicInfo{}, ErrNotFound
		}
		return PublicInfo{}, err
	}
	return info, nil
}

// ListActive returns all active tenants' public metadata via the SECURITY DEFINER helper.
func (r *Repository) ListActive(ctx context.Context) ([]PublicInfo, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, code, name, is_active FROM list_active_tenants()`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []PublicInfo
	for rows.Next() {
		var info PublicInfo
		if err := rows.Scan(&info.ID, &info.Code, &info.Name, &info.IsActive); err != nil {
			return nil, err
		}
		result = append(result, info)
	}
	return result, rows.Err()
}

// GetCurrent reads the active tenant row strictly inside an RLS-scoped transaction.
func (r *Repository) GetCurrent(ctx context.Context, tenantID uuid.UUID) (Detail, error) {
	var detail Detail
	err := db.WithTenantTx(ctx, r.pool, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			SELECT id, code, name, public_key_ed25519, is_active, created_at
			FROM tenants
			LIMIT 1
		`).Scan(&detail.ID, &detail.Code, &detail.Name, &detail.PublicKeyEd25519, &detail.IsActive, &detail.CreatedAt)
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Detail{}, ErrNotFound
		}
		return Detail{}, err
	}
	return detail, nil
}
