package identity

import (
	"time"

	"github.com/google/uuid"

	"github.com/siakadcore/backend/internal/modules/tenant"
	"github.com/siakadcore/backend/internal/platform/auth"
)

type User struct {
	ID                  uuid.UUID  `json:"id"`
	TenantID            uuid.UUID  `json:"tenant_id"`
	Email               string     `json:"email"`
	FullName            string     `json:"full_name"`
	PasswordHash        string     `json:"-"`
	Role                string     `json:"role"`
	ProgramStudyID      *uuid.UUID `json:"program_study_id,omitempty"`
	AdvisorID           *uuid.UUID `json:"advisor_id,omitempty"`
	NIM                 *string    `json:"nim,omitempty"`
	CurriculumVersionID *uuid.UUID `json:"curriculum_version_id,omitempty"`
	LastIPS             *float64   `json:"last_ips,omitempty"`
	CreatedAt           time.Time  `json:"created_at"`
}

type LoginRequest struct {
	TenantCode string `json:"tenant_code"`
	Email      string `json:"email"`
	Password   string `json:"password"`
}

type DemoSwitchRequest struct {
	TenantCode string `json:"tenant_code"`
	Role       string `json:"role"`
	Email      string `json:"email"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

type AuthResponse struct {
	Tokens auth.TokenPair    `json:"tokens"`
	User   User              `json:"user"`
	Tenant tenant.PublicInfo `json:"tenant"`
}

type DemoTenantGroup struct {
	Tenant tenant.PublicInfo `json:"tenant"`
	Users  []User            `json:"users"`
}
