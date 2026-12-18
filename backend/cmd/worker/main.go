package main

import (
	"context"
	"log"

	"github.com/hibiken/asynq"

	"github.com/siakadcore/backend/internal/platform/config"
	"github.com/siakadcore/backend/internal/platform/db"
)

const taskTypePing = "system:ping"

func main() {
	cfg := config.Load()
	ctx := context.Background()

	pool, err := db.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("worker failed to connect to postgres: %v", err)
	}
	defer pool.Close()

	roleName, err := db.VerifyNonSuperuser(ctx, pool)
	if err != nil {
		log.Fatalf("worker RLS safety check failed: %v", err)
	}
	log.Printf("worker connected to postgres as non-superuser role %q (RLS enforced)", roleName)

	srv := asynq.NewServer(
		asynq.RedisClientOpt{Addr: cfg.RedisAddr},
		asynq.Config{
			Concurrency: 10,
			Queues: map[string]int{
				"critical": 6,
				"default":  3,
				"low":      1,
			},
		},
	)

	mux := asynq.NewServeMux()
	mux.HandleFunc(taskTypePing, func(ctx context.Context, t *asynq.Task) error {
		log.Printf("processed %s task (payload=%s)", taskTypePing, string(t.Payload()))
		return nil
	})
	// Fase 3: invoice expiry cron handler
	// Fase 4: Ed25519 transcript PDF generation handler

	log.Printf("SiakadCore Asynq worker listening on redis %s", cfg.RedisAddr)
	if err := srv.Run(mux); err != nil {
		log.Fatalf("asynq worker stopped with error: %v", err)
	}
}
