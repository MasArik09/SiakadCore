package identity

import (
	"context"
	"errors"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/siakadcore/backend/internal/modules/tenant"
	"github.com/siakadcore/backend/internal/platform/auth"
	"github.com/siakadcore/backend/internal/platform/middleware"
)

// TenantLookup is the narrow cross-module contract from the tenant module.
type TenantLookup interface {
	LookupByCode(ctx context.Context, code string) (tenant.PublicInfo, error)
	ListActive(ctx context.Context) ([]tenant.PublicInfo, error)
}

type Handler struct {
	repo           *Repository
	tenants        TenantLookup
	jwtMgr         *auth.JWTManager
	enableDemoMode bool
}

func NewHandler(repo *Repository, tenants TenantLookup, jwtMgr *auth.JWTManager, enableDemoMode bool) *Handler {
	return &Handler{
		repo:           repo,
		tenants:        tenants,
		jwtMgr:         jwtMgr,
		enableDemoMode: enableDemoMode,
	}
}

func (h *Handler) Login(c *fiber.Ctx) error {
	var req LoginRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}

	req.TenantCode = strings.TrimSpace(req.TenantCode)
	if req.TenantCode == "" {
		req.TenantCode = strings.TrimSpace(c.Get("X-Tenant-Code"))
	}
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))

	if req.TenantCode == "" || req.Email == "" || req.Password == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "tenant_code, email, and password are required",
		})
	}

	tInfo, err := h.tenants.LookupByCode(c.UserContext(), req.TenantCode)
	if err != nil || !tInfo.IsActive {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "invalid credentials"})
	}

	user, err := h.repo.FindByEmail(c.UserContext(), tInfo.ID, req.Email)
	if err != nil || !auth.VerifyPassword(user.PasswordHash, req.Password) {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "invalid credentials"})
	}

	return h.respondWithTokens(c, tInfo, user)
}

func (h *Handler) Refresh(c *fiber.Ctx) error {
	var req RefreshRequest
	if err := c.BodyParser(&req); err != nil || strings.TrimSpace(req.RefreshToken) == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "refresh_token is required"})
	}

	claims, err := h.jwtMgr.Parse(strings.TrimSpace(req.RefreshToken), auth.TokenTypeRefresh)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "invalid or expired refresh token"})
	}

	tInfo, err := h.tenants.LookupByCode(c.UserContext(), claims.TenantCode)
	if err != nil || !tInfo.IsActive || tInfo.ID != claims.TenantID {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "tenant is no longer active"})
	}

	user, err := h.repo.FindByID(c.UserContext(), tInfo.ID, claims.UserID)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "user not found"})
	}

	return h.respondWithTokens(c, tInfo, user)
}

func (h *Handler) ListDemoAccounts(c *fiber.Ctx) error {
	if !h.enableDemoMode {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "demo mode is disabled"})
	}

	activeTenants, err := h.tenants.ListActive(c.UserContext())
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to load tenants"})
	}

	groups := make([]DemoTenantGroup, 0, len(activeTenants))
	for _, tInfo := range activeTenants {
		users, _, err := h.repo.ListAll(c.UserContext(), tInfo.ID)
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to load demo users"})
		}
		groups = append(groups, DemoTenantGroup{
			Tenant: tInfo,
			Users:  users,
		})
	}

	return c.JSON(fiber.Map{"data": groups})
}

func (h *Handler) DemoSwitch(c *fiber.Ctx) error {
	if !h.enableDemoMode {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "demo mode is disabled"})
	}

	var req DemoSwitchRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}

	req.TenantCode = strings.TrimSpace(req.TenantCode)
	req.Role = strings.TrimSpace(strings.ToLower(req.Role))
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))

	if req.TenantCode == "" || (req.Role == "" && req.Email == "") {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "tenant_code and either role or email are required",
		})
	}

	tInfo, err := h.tenants.LookupByCode(c.UserContext(), req.TenantCode)
	if err != nil {
		if errors.Is(err, tenant.ErrNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "tenant not found"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to lookup tenant"})
	}
	if !tInfo.IsActive {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "tenant is inactive"})
	}

	var user User
	if req.Email != "" {
		user, err = h.repo.FindByEmail(c.UserContext(), tInfo.ID, req.Email)
	} else {
		user, err = h.repo.FindFirstByRole(c.UserContext(), tInfo.ID, req.Role)
	}
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "demo account not found"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to load demo account"})
	}

	return h.respondWithTokens(c, tInfo, user)
}

func (h *Handler) Me(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	user, err := h.repo.FindByID(c.UserContext(), claims.TenantID, claims.UserID)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "user not found"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to load user"})
	}

	return c.JSON(fiber.Map{
		"data": fiber.Map{
			"user": user,
			"tenant": tenant.PublicInfo{
				ID:       claims.TenantID,
				Code:     claims.TenantCode,
				Name:     claims.TenantName,
				IsActive: true,
			},
		},
	})
}

func (h *Handler) ListUsers(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	users, total, err := h.repo.ListAll(c.UserContext(), claims.TenantID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to list users"})
	}

	return c.JSON(fiber.Map{
		"data": users,
		"meta": fiber.Map{
			"count":           len(users),
			"total_count":     total,
			"tenant_id":       claims.TenantID,
			"tenant_code":     claims.TenantCode,
			"rls_enforced":    true,
			"isolation_layer": "postgresql_force_rls_set_local",
			"query_note":      "Executed SELECT ... FROM users without WHERE tenant_id",
		},
	})
}

func (h *Handler) respondWithTokens(c *fiber.Ctx, tInfo tenant.PublicInfo, user User) error {
	pair, err := h.jwtMgr.GeneratePair(auth.Subject{
		UserID:         user.ID,
		TenantID:       tInfo.ID,
		TenantCode:     tInfo.Code,
		TenantName:     tInfo.Name,
		Role:           user.Role,
		ProgramStudyID: user.ProgramStudyID,
		Email:          user.Email,
		FullName:       user.FullName,
	})
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to issue tokens"})
	}

	return c.JSON(fiber.Map{
		"data": AuthResponse{
			Tokens: pair,
			User:   user,
			Tenant: tInfo,
		},
	})
}
