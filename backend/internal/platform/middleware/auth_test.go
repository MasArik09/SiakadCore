package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/siakadcore/backend/internal/platform/auth"
)

func TestRequireAuthAndTenantMismatch(t *testing.T) {
	mgr := auth.NewJWTManager("test-secret-key-at-least-16-chars", 15*time.Minute, time.Hour)
	prodiID := uuid.New()
	pair, err := mgr.GeneratePair(auth.Subject{
		UserID:         uuid.New(),
		TenantID:       uuid.New(),
		TenantCode:     "kampus-a",
		TenantName:     "Kampus A",
		Role:           "admin_prodi",
		ProgramStudyID: &prodiID,
		Email:          "prodi.if@kampus-a.ac.id",
		FullName:       "Admin Prodi",
	})
	if err != nil {
		t.Fatalf("GeneratePair: %v", err)
	}

	app := fiber.New()
	app.Get("/protected", RequireAuth(mgr), func(c *fiber.Ctx) error {
		return c.SendStatus(fiber.StatusOK)
	})
	app.Get("/admin-only", RequireAuth(mgr), RequireRoles("admin_kampus", "admin_prodi"), func(c *fiber.Ctx) error {
		return c.SendStatus(fiber.StatusOK)
	})
	app.Get("/student-only", RequireAuth(mgr), RequireRoles("mahasiswa"), func(c *fiber.Ctx) error {
		return c.SendStatus(fiber.StatusOK)
	})

	cases := []struct {
		name       string
		path       string
		authHeader string
		tenantHdr  string
		wantStatus int
	}{
		{
			name:       "missing authorization header returns 401",
			path:       "/protected",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "refresh token rejected on access endpoint",
			path:       "/protected",
			authHeader: "Bearer " + pair.RefreshToken,
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:       "valid token with matching X-Tenant-Code returns 200",
			path:       "/protected",
			authHeader: "Bearer " + pair.AccessToken,
			tenantHdr:  "KAMPUS-A",
			wantStatus: http.StatusOK,
		},
		{
			name:       "mismatched X-Tenant-Code returns 403",
			path:       "/protected",
			authHeader: "Bearer " + pair.AccessToken,
			tenantHdr:  "kampus-b",
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "allowed role passes RequireRoles",
			path:       "/admin-only",
			authHeader: "Bearer " + pair.AccessToken,
			wantStatus: http.StatusOK,
		},
		{
			name:       "disallowed role blocked by RequireRoles with 403",
			path:       "/student-only",
			authHeader: "Bearer " + pair.AccessToken,
			wantStatus: http.StatusForbidden,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			if tc.authHeader != "" {
				req.Header.Set("Authorization", tc.authHeader)
			}
			if tc.tenantHdr != "" {
				req.Header.Set("X-Tenant-Code", tc.tenantHdr)
			}
			resp, err := app.Test(req)
			if err != nil {
				t.Fatalf("app.Test: %v", err)
			}
			if resp.StatusCode != tc.wantStatus {
				t.Fatalf("status=%d, want %d", resp.StatusCode, tc.wantStatus)
			}
		})
	}
}
