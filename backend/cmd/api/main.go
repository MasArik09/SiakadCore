package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/hibiken/asynq"

	"github.com/siakadcore/backend/internal/modules/academic"
	"github.com/siakadcore/backend/internal/modules/billing"
	"github.com/siakadcore/backend/internal/modules/enrollment"
	"github.com/siakadcore/backend/internal/modules/grading"
	"github.com/siakadcore/backend/internal/modules/identity"
	"github.com/siakadcore/backend/internal/modules/tenant"
	"github.com/siakadcore/backend/internal/platform/auth"
	"github.com/siakadcore/backend/internal/platform/config"
	"github.com/siakadcore/backend/internal/platform/db"
	"github.com/siakadcore/backend/internal/platform/middleware"
	platformredis "github.com/siakadcore/backend/internal/platform/redis"
)

func main() {
	cfg := config.Load()
	if err := cfg.ValidateAPI(); err != nil {
		log.Fatalf("invalid configuration: %v", err)
	}

	ctx := context.Background()

	pool, err := db.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("failed to connect to postgres: %v", err)
	}
	defer pool.Close()

	roleName, err := db.VerifyNonSuperuser(ctx, pool)
	if err != nil {
		log.Fatalf("RLS safety check failed: %v", err)
	}
	log.Printf("connected to postgres as non-superuser role %q (RLS enforced)", roleName)

	redisClient, err := platformredis.NewClient(ctx, cfg.RedisAddr)
	if err != nil {
		log.Fatalf("failed to connect to redis: %v", err)
	}
	defer func() { _ = redisClient.Close() }()
	log.Printf("connected to redis at %s", cfg.RedisAddr)

	jwtMgr := auth.NewJWTManager(cfg.JWTSecret, cfg.JWTAccessTTL, cfg.JWTRefreshTTL)

	tenantRepo := tenant.NewRepository(pool)
	tenantHandler := tenant.NewHandler(tenantRepo)

	identityRepo := identity.NewRepository(pool)
	identityHandler := identity.NewHandler(identityRepo, tenantRepo, jwtMgr, cfg.EnableDemoMode)

	mockProvider := billing.NewMockPaymentProvider(cfg.PaymentWebhookSecret)
	payMockProvider := billing.NewPayMockProvider(billing.PayMockConfig{
		BaseURL:        cfg.PayMockBaseURL,
		SecretKey:      cfg.PayMockSecretKey,
		WebhookSecret:  cfg.PayMockWebhookSecret,
		DefaultChannel: cfg.PayMockDefaultChannel,
		AppPublicURL:   cfg.AppPublicURL,
	})
	var activeProvider billing.PaymentProvider = mockProvider
	if strings.EqualFold(cfg.PaymentProvider, "paymock") {
		activeProvider = payMockProvider
		log.Printf("billing payment provider: PayMock Studio (%s)", cfg.PayMockBaseURL)
	} else {
		log.Printf("billing payment provider: internal MockPaymentProvider")
	}
	billingService := billing.NewService(pool, activeProvider, mockProvider, payMockProvider, cfg.EnableDemoMode)
	billingHandler := billing.NewHandler(billingService)

	quotaGatekeeper := enrollment.NewQuotaGatekeeper(redisClient)
	enrollmentService := enrollment.NewService(pool, quotaGatekeeper, billingService)
	enrollmentHandler := enrollment.NewHandler(enrollmentService)

	academicRepo := academic.NewRepository(pool)
	academicHandler := academic.NewHandler(academicRepo, quotaGatekeeper)

	asynqClient := asynq.NewClient(asynq.RedisClientOpt{Addr: cfg.RedisAddr})
	defer func() { _ = asynqClient.Close() }()

	gradingService := grading.NewService(pool, asynqClient, cfg.TenantKeyEncryptionSecret, cfg.TranscriptStorageDir, cfg.AppPublicURL)
	gradingHandler := grading.NewHandler(gradingService)

	// Warm Redis quota counters from PostgreSQL for all active tenants on startup.
	if tenants, err := tenantRepo.ListActive(ctx); err == nil {
		totalSynced := 0
		for _, t := range tenants {
			if n, syncErr := enrollmentService.SyncTenantQuotas(ctx, t.ID); syncErr == nil {
				totalSynced += n
			} else {
				log.Printf("warn: failed to sync quotas for tenant %s: %v", t.Code, syncErr)
			}
		}
		log.Printf("synced %d class section quota counter(s) to redis", totalSynced)
	}

	app := fiber.New(fiber.Config{
		AppName:      "SiakadCore API",
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
	})

	app.Use(recover.New())
	app.Use(logger.New())
	app.Use(cors.New(cors.Config{
		AllowOrigins:     cfg.CORSOrigins,
		AllowMethods:     "GET,POST,PUT,PATCH,DELETE,OPTIONS",
		AllowHeaders:     "Origin,Content-Type,Accept,Authorization,X-Tenant-Code",
		AllowCredentials: true,
	}))

	app.Get("/health", func(c *fiber.Ctx) error {
		hCtx, cancel := context.WithTimeout(c.UserContext(), 2*time.Second)
		defer cancel()

		dbStatus := "ok"
		if err := pool.Ping(hCtx); err != nil {
			dbStatus = "error"
		}
		redisStatus := "ok"
		if err := redisClient.Ping(hCtx).Err(); err != nil {
			redisStatus = "error"
		}
		statusCode := fiber.StatusOK
		overall := "ok"
		if dbStatus != "ok" || redisStatus != "ok" {
			statusCode = fiber.StatusServiceUnavailable
			overall = "degraded"
		}

		return c.Status(statusCode).JSON(fiber.Map{
			"status":  overall,
			"service": "siakadcore-api",
			"dependencies": fiber.Map{
				"postgres": dbStatus,
				"redis":    redisStatus,
			},
			"db_role":   roleName,
			"demo_mode": cfg.EnableDemoMode,
		})
	})

	v1 := app.Group("/api/v1")

	authGroup := v1.Group("/auth")
	authGroup.Post("/login", identityHandler.Login)
	authGroup.Post("/refresh", identityHandler.Refresh)
	authGroup.Get("/demo-accounts", identityHandler.ListDemoAccounts)
	authGroup.Post("/demo-switch", identityHandler.DemoSwitch)
	authGroup.Get("/me", middleware.RequireAuth(jwtMgr), identityHandler.Me)

	// Public Payment Gateway Webhooks (no JWT; verified strictly via HMAC-SHA256)
	v1.Post("/webhooks/payment", billingHandler.HandlePaymentWebhook)
	v1.Post("/webhooks/paymock", billingHandler.HandlePayMockWebhook)

	// Public Cryptographic Transcript Verification (no JWT; narrow SECURITY DEFINER + Dual Tamper Check)
	v1.Get("/verify/:job_id", gradingHandler.VerifyPublic)

	protected := v1.Group("", middleware.RequireAuth(jwtMgr))
	protected.Get("/tenants/current", tenantHandler.GetCurrent)
	protected.Get("/users", identityHandler.ListUsers)

	adminOnly := middleware.RequireRoles("super_admin", "admin_kampus", "admin_prodi")
	studentOnly := middleware.RequireRoles("mahasiswa")
	advisorOnly := middleware.RequireRoles("dosen", "admin_prodi", "admin_kampus")

	// Academic & Curriculum Versioning (Fase 2.1 + Hardening)
	protected.Get("/terms", academicHandler.ListTerms)
	protected.Get("/curriculums", academicHandler.ListCurriculums)
	protected.Post("/curriculums", adminOnly, academicHandler.CreateCurriculum)
	protected.Get("/curriculums/:id/prerequisites", academicHandler.ListPrerequisites)
	protected.Post("/curriculums/:id/prerequisites", adminOnly, academicHandler.AddPrerequisite)
	protected.Delete("/curriculums/:id/prerequisites", adminOnly, academicHandler.DeletePrerequisite)
	protected.Get("/courses", academicHandler.ListCourses)
	protected.Post("/courses", adminOnly, academicHandler.CreateCourse)
	protected.Get("/classes", academicHandler.ListClasses)
	protected.Post("/classes", adminOnly, academicHandler.CreateClass)

	// High-Concurrency KRS Engine (Fase 2.2)
	protected.Post("/krs/submit", studentOnly, enrollmentHandler.Submit)
	protected.Get("/krs/my", studentOnly, enrollmentHandler.ListMy)
	protected.Get("/krs/completed", studentOnly, enrollmentHandler.ListCompleted)
	protected.Get("/krs/advisees", advisorOnly, enrollmentHandler.ListAdvisees)
	protected.Patch("/krs/:id/approve", advisorOnly, enrollmentHandler.Approve)
	protected.Post("/krs/sync-quotas", adminOnly, enrollmentHandler.SyncQuotas)

	// Immutable Tuition Billing & Payment Simulator (Fase 3)
	protected.Get("/invoices/my", studentOnly, billingHandler.ListMyInvoices)
	protected.Get("/invoices", adminOnly, billingHandler.ListTenantInvoices)
	protected.Post("/invoices", adminOnly, billingHandler.CreateInvoice)
	protected.Get("/invoices/:id/ledger", billingHandler.ListInvoiceLedger)
	protected.Post("/simulator/payment-actions", billingHandler.RunSimulator)

	// Grading State Machine, Immutable Audit Log & Ed25519 Transcripts (Fase 4)
	gradeActors := middleware.RequireRoles("dosen", "admin_prodi", "admin_kampus", "super_admin")
	protected.Get("/grades", gradingHandler.ListGrades)
	protected.Patch("/grades/:id/transition", gradeActors, gradingHandler.TransitionGrade)
	protected.Get("/audit-logs", adminOnly, gradingHandler.ListAuditLogs)
	protected.Post("/transcripts/generate", studentOnly, gradingHandler.GenerateTranscript)
	protected.Get("/transcripts", gradingHandler.ListTranscripts)
	protected.Get("/transcripts/:job_id/download", gradingHandler.DownloadTranscript)

	addr := ":" + cfg.APIPort
	go func() {
		log.Printf("SiakadCore API listening on %s", addr)
		if err := app.Listen(addr); err != nil {
			log.Printf("server stopped: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("shutting down API server...")
	if err := app.ShutdownWithTimeout(10 * time.Second); err != nil {
		log.Printf("graceful shutdown error: %v", err)
	}
}
