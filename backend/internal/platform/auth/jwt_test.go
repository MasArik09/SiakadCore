package auth

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestJWTManagerRoundTripAndTypeEnforcement(t *testing.T) {
	mgr := NewJWTManager("test-secret-key-at-least-16-chars", 15*time.Minute, time.Hour)
	prodiID := uuid.New()
	sub := Subject{
		UserID:         uuid.New(),
		TenantID:       uuid.New(),
		TenantCode:     "kampus-a",
		TenantName:     "Universitas Nusantara",
		Role:           "admin_prodi",
		ProgramStudyID: &prodiID,
		Email:          "prodi.if@kampus-a.ac.id",
		FullName:       "Dr. Nabila Kusuma",
	}

	pair, err := mgr.GeneratePair(sub)
	if err != nil {
		t.Fatalf("GeneratePair: %v", err)
	}
	if pair.TokenType != "Bearer" || pair.AccessToken == "" || pair.RefreshToken == "" {
		t.Fatalf("unexpected token pair: %+v", pair)
	}

	claims, err := mgr.Parse(pair.AccessToken, TokenTypeAccess)
	if err != nil {
		t.Fatalf("Parse access: %v", err)
	}
	if claims.UserID != sub.UserID || claims.TenantID != sub.TenantID || claims.Role != sub.Role || claims.TenantCode != sub.TenantCode {
		t.Fatalf("claims mismatch: got %+v, want %+v", claims, sub)
	}
	if claims.ProgramStudyID == nil || *claims.ProgramStudyID != prodiID {
		t.Fatalf("program_study_id mismatch: got %v, want %s", claims.ProgramStudyID, prodiID)
	}

	if _, err := mgr.Parse(pair.RefreshToken, TokenTypeAccess); err != ErrWrongTokenType {
		t.Fatalf("expected ErrWrongTokenType when passing refresh token as access, got %v", err)
	}

	otherMgr := NewJWTManager("different-secret-key-for-testing", 15*time.Minute, time.Hour)
	if _, err := otherMgr.Parse(pair.AccessToken, TokenTypeAccess); err != ErrInvalidToken {
		t.Fatalf("expected ErrInvalidToken for wrong secret, got %v", err)
	}
}

func TestPasswordHashAndVerify(t *testing.T) {
	hash, err := HashPassword("Password123!")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !VerifyPassword(hash, "Password123!") {
		t.Fatal("expected valid password to verify")
	}
	if VerifyPassword(hash, "WrongPassword!") {
		t.Fatal("expected invalid password to fail verification")
	}
}
