package middleware

import (
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/siakadcore/backend/internal/platform/auth"
)

const claimsLocalKey = "auth_claims"

// RequireAuth validates the Bearer access token and, when X-Tenant-Code is sent,
// verifies it matches the tenant_code claim inside the JWT (PRD F-1.1).
func RequireAuth(jwtMgr *auth.JWTManager) fiber.Handler {
	return func(c *fiber.Ctx) error {
		header := strings.TrimSpace(c.Get("Authorization"))
		if header == "" {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "missing authorization header",
			})
		}

		parts := strings.SplitN(header, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || strings.TrimSpace(parts[1]) == "" {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "invalid authorization header format",
			})
		}

		claims, err := jwtMgr.Parse(strings.TrimSpace(parts[1]), auth.TokenTypeAccess)
		if err != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "invalid or expired access token",
			})
		}

		if hdrTenant := strings.TrimSpace(c.Get("X-Tenant-Code")); hdrTenant != "" {
			if !strings.EqualFold(hdrTenant, claims.TenantCode) {
				return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
					"error": "tenant context mismatch between header and token",
				})
			}
		}

		c.Locals(claimsLocalKey, claims)
		return c.Next()
	}
}

// GetClaims retrieves verified JWT claims stored by RequireAuth.
func GetClaims(c *fiber.Ctx) *auth.Claims {
	claims, _ := c.Locals(claimsLocalKey).(*auth.Claims)
	return claims
}
