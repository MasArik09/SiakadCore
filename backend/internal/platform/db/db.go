package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const tenantSettingKey = "app.current_tenant_id"

var ErrInvalidTenantID = errors.New("invalid or empty tenant_id")

// NewPool creates and verifies a PostgreSQL connection pool.
func NewPool(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	cfg.MaxConns = 25
	cfg.MinConns = 2
	cfg.MaxConnLifetime = 30 * time.Minute
	cfg.MaxConnIdleTime = 5 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create pgx pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}

// VerifyNonSuperuser ensures the pool is connected as a role subject to PostgreSQL RLS.
func VerifyNonSuperuser(ctx context.Context, pool *pgxpool.Pool) (string, error) {
	var currentUser string
	var isSuper, bypassRLS bool
	err := pool.QueryRow(ctx, `
		SELECT current_user, r.rolsuper, r.rolbypassrls
		FROM pg_roles r
		WHERE r.rolname = current_user
	`).Scan(&currentUser, &isSuper, &bypassRLS)
	if err != nil {
		return "", fmt.Errorf("inspect database role privileges: %w", err)
	}
	if isSuper || bypassRLS {
		return currentUser, fmt.Errorf("database role %q must not be superuser or bypass RLS (rolsuper=%v, rolbypassrls=%v)", currentUser, isSuper, bypassRLS)
	}
	return currentUser, nil
}

// WithTenantTx executes fn inside a transaction scoped strictly to tenantID via
// transaction-local PostgreSQL config (set_config(..., true) == SET LOCAL).
// When the transaction ends, PostgreSQL automatically clears the tenant context
// before returning the connection to the pool.
func WithTenantTx(ctx context.Context, pool *pgxpool.Pool, tenantID uuid.UUID, fn func(tx pgx.Tx) error) error {
	if tenantID == uuid.Nil {
		return ErrInvalidTenantID
	}

	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("begin tenant transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if _, err := tx.Exec(ctx, "SELECT set_config($1, $2, true)", tenantSettingKey, tenantID.String()); err != nil {
		return fmt.Errorf("set tenant RLS context: %w", err)
	}

	if err := fn(tx); err != nil {
		return err
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tenant transaction: %w", err)
	}
	return nil
}
