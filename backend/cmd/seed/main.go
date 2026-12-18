package main

import (
	"context"
	"log"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/siakadcore/backend/internal/platform/auth"
	"github.com/siakadcore/backend/internal/platform/config"
	"github.com/siakadcore/backend/internal/platform/crypto"
	"github.com/siakadcore/backend/internal/platform/db"
)

const defaultDemoPassword = "Password123!"

type seedUser struct {
	Email          string
	FullName       string
	Role           string
	ProgramStudyID *uuid.UUID
	AdvisorEmail   string
}

type seedCampus struct {
	Code  string
	Name  string
	Users []seedUser
}

func main() {
	cfg := config.Load()
	ctx := context.Background()

	pool, err := db.NewPool(ctx, cfg.DatabaseAdminURL)
	if err != nil {
		log.Fatalf("seed failed to connect to postgres (admin): %v", err)
	}
	defer pool.Close()

	passwordHash, err := auth.HashPassword(defaultDemoPassword)
	if err != nil {
		log.Fatalf("hash demo password: %v", err)
	}

	prodiIF := uuid.MustParse("11111111-1111-4111-8111-111111111101")
	prodiSI := uuid.MustParse("22222222-2222-4222-8222-222222222201")

	campuses := []seedCampus{
		{
			Code: "kampus-a",
			Name: "Universitas Nusantara (Kampus A)",
			Users: []seedUser{
				{
					Email:    "admin@kampus-a.ac.id",
					FullName: "Raka Pratama",
					Role:     "admin_kampus",
				},
				{
					Email:          "prodi.if@kampus-a.ac.id",
					FullName:       "Dr. Nabila Kusuma",
					Role:           "admin_prodi",
					ProgramStudyID: &prodiIF,
				},
				{
					Email:          "dosen.wali@kampus-a.ac.id",
					FullName:       "Prof. Hendra Wijaya",
					Role:           "dosen",
					ProgramStudyID: &prodiIF,
				},
				{
					Email:          "mahasiswa@kampus-a.ac.id",
					FullName:       "Alya Putri Santoso",
					Role:           "mahasiswa",
					ProgramStudyID: &prodiIF,
					AdvisorEmail:   "dosen.wali@kampus-a.ac.id",
				},
			},
		},
		{
			Code: "kampus-b",
			Name: "Institut Teknologi Merdeka (Kampus B)",
			Users: []seedUser{
				{
					Email:    "admin@kampus-b.ac.id",
					FullName: "Bima Mahendra",
					Role:     "admin_kampus",
				},
				{
					Email:          "prodi.si@kampus-b.ac.id",
					FullName:       "Dr. Sinta Maharani",
					Role:           "admin_prodi",
					ProgramStudyID: &prodiSI,
				},
				{
					Email:          "dosen.wali@kampus-b.ac.id",
					FullName:       "Ir. Dimas Nugroho, M.T.",
					Role:           "dosen",
					ProgramStudyID: &prodiSI,
				},
				{
					Email:          "mahasiswa@kampus-b.ac.id",
					FullName:       "Farhan Akbar Hakim",
					Role:           "mahasiswa",
					ProgramStudyID: &prodiSI,
					AdvisorEmail:   "dosen.wali@kampus-b.ac.id",
				},
			},
		},
	}

	for _, campus := range campuses {
		tenantID, err := upsertTenant(ctx, pool, campus.Code, campus.Name, cfg.TenantKeyEncryptionSecret)
		if err != nil {
			log.Fatalf("seed tenant %s: %v", campus.Code, err)
		}

		userIDsByEmail := make(map[string]uuid.UUID, len(campus.Users))
		for _, u := range campus.Users {
			var advisorID *uuid.UUID
			if u.AdvisorEmail != "" {
				if id, ok := userIDsByEmail[u.AdvisorEmail]; ok {
					advisorID = &id
				}
			}

			uid, err := upsertUser(ctx, pool, tenantID, u, passwordHash, advisorID)
			if err != nil {
				log.Fatalf("seed user %s: %v", u.Email, err)
			}
			userIDsByEmail[u.Email] = uid
		}
		log.Printf("seeded tenant %s (%s) with %d demo users", campus.Code, tenantID, len(campus.Users))
	}

	log.Printf("seeding complete (default demo password: %s)", defaultDemoPassword)
}

func upsertTenant(ctx context.Context, pool *pgxpool.Pool, code, name, encSecret string) (uuid.UUID, error) {
	pubKey, encPrivKey, err := crypto.GenerateTenantKeyPair(encSecret)
	if err != nil {
		return uuid.Nil, err
	}

	var id uuid.UUID
	err = pool.QueryRow(ctx, `
		INSERT INTO tenants (code, name, public_key_ed25519, encrypted_private_key, is_active)
		VALUES ($1, $2, $3, $4, TRUE)
		ON CONFLICT (code) DO UPDATE SET name = EXCLUDED.name, is_active = TRUE
		RETURNING id
	`, code, name, pubKey, encPrivKey).Scan(&id)
	return id, err
}

func upsertUser(ctx context.Context, pool *pgxpool.Pool, tenantID uuid.UUID, u seedUser, passwordHash string, advisorID *uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := pool.QueryRow(ctx, `
		INSERT INTO users (tenant_id, email, full_name, password_hash, role, program_study_id, advisor_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (tenant_id, email) DO UPDATE
		SET full_name = EXCLUDED.full_name,
		    role = EXCLUDED.role,
		    program_study_id = EXCLUDED.program_study_id,
		    advisor_id = EXCLUDED.advisor_id
		RETURNING id
	`, tenantID, u.Email, u.FullName, passwordHash, u.Role, u.ProgramStudyID, advisorID).Scan(&id)
	return id, err
}
