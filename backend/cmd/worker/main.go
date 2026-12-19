package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/hibiken/asynq"

	"github.com/siakadcore/backend/internal/modules/billing"
	"github.com/siakadcore/backend/internal/modules/grading"
	"github.com/siakadcore/backend/internal/modules/tenant"
	"github.com/siakadcore/backend/internal/platform/config"
	"github.com/siakadcore/backend/internal/platform/db"
)

const (
	taskTypePing                = "system:ping"
	taskTypeExpireOverdueUKT    = "billing:expire_invoices"
)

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

	tenantRepo := tenant.NewRepository(pool)
	mockProvider := billing.NewMockPaymentProvider(cfg.PaymentWebhookSecret)
	billingService := billing.NewService(pool, mockProvider, mockProvider, nil, false)
	gradingService := grading.NewService(pool, nil, cfg.TenantKeyEncryptionSecret, cfg.TranscriptStorageDir, cfg.AppPublicURL)

	redisOpt := asynq.RedisClientOpt{Addr: cfg.RedisAddr}

	srv := asynq.NewServer(
		redisOpt,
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

	// Fase 3: RLS-safe per-tenant cron handler for expiring overdue UNPAID invoices.
	mux.HandleFunc(taskTypeExpireOverdueUKT, func(ctx context.Context, _ *asynq.Task) error {
		tenants, err := tenantRepo.ListActive(ctx)
		if err != nil {
			return err
		}
		totalExpired := 0
		for _, tInfo := range tenants {
			n, expErr := billingService.ExpireOverdueInvoicesForTenant(ctx, tInfo.ID)
			if expErr != nil {
				log.Printf("warn: expire overdue invoices for tenant %s: %v", tInfo.Code, expErr)
				continue
			}
			totalExpired += n
		}
		if totalExpired > 0 {
			log.Printf("billing cron: marked %d overdue invoice(s) as EXPIRED across %d tenant(s)", totalExpired, len(tenants))
		}
		return nil
	})
	// Fase 4: Ed25519 transcript PDF generation handler (writes to shared volume transcripts_data).
	mux.HandleFunc(grading.TaskTypeGenerateTranscript, func(ctx context.Context, t *asynq.Task) error {
		var payload grading.GenerateTranscriptTaskPayload
		if err := json.Unmarshal(t.Payload(), &payload); err != nil {
			return fmt.Errorf("invalid transcript task payload: %w", err)
		}
		log.Printf("transcript worker: generating signed PDF job=%s tenant=%s student=%s", payload.JobID, payload.TenantID, payload.StudentID)
		if err := gradingService.ProcessTranscriptJob(ctx, payload.TenantID, payload.JobID, payload.StudentID); err != nil {
			log.Printf("transcript worker: job=%s failed: %v", payload.JobID, err)
			return err
		}
		log.Printf("transcript worker: job=%s completed & signed (Ed25519)", payload.JobID)
		return nil
	})

	scheduler := asynq.NewScheduler(redisOpt, &asynq.SchedulerOpts{
		Location: time.UTC,
	})
	if _, err := scheduler.Register("* * * * *", asynq.NewTask(taskTypeExpireOverdueUKT, nil), asynq.Queue("default")); err != nil {
		log.Fatalf("failed to register invoice expiry cron: %v", err)
	}
	go func() {
		log.Printf("SiakadCore Asynq scheduler started (cron: %s every minute)", taskTypeExpireOverdueUKT)
		if err := scheduler.Run(); err != nil {
			log.Printf("asynq scheduler stopped: %v", err)
		}
	}()
	defer scheduler.Shutdown()

	log.Printf("SiakadCore Asynq worker listening on redis %s", cfg.RedisAddr)
	if err := srv.Run(mux); err != nil {
		log.Fatalf("asynq worker stopped with error: %v", err)
	}
}
