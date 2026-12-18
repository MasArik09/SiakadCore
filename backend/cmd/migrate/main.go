package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	_ "github.com/golang-migrate/migrate/v4/source/file"

	"github.com/siakadcore/backend/internal/platform/config"
)

func main() {
	if len(os.Args) < 2 {
		log.Fatalf("usage: migrate [up | down [steps] | version]")
	}

	cfg := config.Load()
	if cfg.DatabaseAdminURL == "" {
		log.Fatal("DATABASE_ADMIN_URL is required for migrations")
	}

	migrationsDir := os.Getenv("MIGRATIONS_DIR")
	if migrationsDir == "" {
		migrationsDir = "migrations"
	}
	absDir, err := filepath.Abs(migrationsDir)
	if err != nil {
		log.Fatalf("resolve migrations dir: %v", err)
	}
	sourceURL := "file://" + filepath.ToSlash(absDir)
	dbURL := toPGX5Scheme(cfg.DatabaseAdminURL)

	m, err := migrate.New(sourceURL, dbURL)
	if err != nil {
		log.Fatalf("initialize migrator: %v", err)
	}
	defer func() {
		_, _ = m.Close()
	}()

	cmd := os.Args[1]
	switch cmd {
	case "up":
		if err := m.Up(); err != nil {
			if errors.Is(err, migrate.ErrNoChange) {
				log.Println("migrations: already up to date")
				return
			}
			log.Fatalf("migrate up failed: %v", err)
		}
		log.Println("migrations: applied successfully")
	case "down":
		steps := 1
		if len(os.Args) >= 3 {
			parsed, err := strconv.Atoi(os.Args[2])
			if err != nil || parsed <= 0 {
				log.Fatalf("invalid down steps: %q", os.Args[2])
			}
			steps = parsed
		}
		if err := m.Steps(-steps); err != nil {
			if errors.Is(err, migrate.ErrNoChange) {
				log.Println("migrations: nothing to roll back")
				return
			}
			log.Fatalf("migrate down failed: %v", err)
		}
		log.Printf("migrations: rolled back %d step(s)", steps)
	case "version":
		v, dirty, err := m.Version()
		if errors.Is(err, migrate.ErrNilVersion) {
			fmt.Println("version: none")
			return
		}
		if err != nil {
			log.Fatalf("read version failed: %v", err)
		}
		fmt.Printf("version: %d (dirty=%v)\n", v, dirty)
	default:
		log.Fatalf("unknown command %q (expected up, down, or version)", cmd)
	}
}

func toPGX5Scheme(raw string) string {
	switch {
	case strings.HasPrefix(raw, "postgres://"):
		return "pgx5://" + strings.TrimPrefix(raw, "postgres://")
	case strings.HasPrefix(raw, "postgresql://"):
		return "pgx5://" + strings.TrimPrefix(raw, "postgresql://")
	default:
		return raw
	}
}
