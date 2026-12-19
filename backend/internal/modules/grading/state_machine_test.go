package grading

import (
	"errors"
	"testing"

	"github.com/siakadcore/backend/internal/platform/crypto"
)

func TestScoreToGrade(t *testing.T) {
	cases := []struct {
		score  float64
		letter string
		gp     float64
	}{
		{95.0, "A", 4.00},
		{85.0, "A", 4.00},
		{82.5, "A-", 3.75},
		{77.0, "B+", 3.50},
		{72.0, "B", 3.00},
		{66.0, "B-", 2.75},
		{61.0, "C+", 2.50},
		{56.0, "C", 2.00},
		{48.0, "D", 1.00},
		{30.0, "E", 0.00},
	}

	for _, tc := range cases {
		letter, gp := ScoreToGrade(tc.score)
		if letter != tc.letter || gp != tc.gp {
			t.Errorf("ScoreToGrade(%.2f) = (%q, %.2f), want (%q, %.2f)", tc.score, letter, gp, tc.letter, tc.gp)
		}
	}
}

func TestValidateTransition(t *testing.T) {
	score88 := 88.0
	score75 := 75.0
	badScore := 105.0

	t.Run("happy path DRAFT -> SUBMITTED -> APPROVED_PRODI -> LOCKED_ACADEMIC", func(t *testing.T) {
		if err := ValidateTransition(StatusDraft, StatusSubmitted, "dosen", &score88, ""); err != nil {
			t.Fatalf("DRAFT -> SUBMITTED by dosen should pass, got: %v", err)
		}
		if err := ValidateTransition(StatusSubmitted, StatusApprovedProdi, "admin_prodi", nil, ""); err != nil {
			t.Fatalf("SUBMITTED -> APPROVED_PRODI by admin_prodi should pass, got: %v", err)
		}
		if err := ValidateTransition(StatusApprovedProdi, StatusLockedAcademic, "admin_kampus", nil, ""); err != nil {
			t.Fatalf("APPROVED_PRODI -> LOCKED_ACADEMIC by admin_kampus should pass, got: %v", err)
		}
	})

	t.Run("illegal jumps are rejected", func(t *testing.T) {
		if err := ValidateTransition(StatusDraft, StatusLockedAcademic, "admin_kampus", &score88, ""); !errors.Is(err, ErrInvalidTransition) {
			t.Fatalf("expected ErrInvalidTransition for DRAFT -> LOCKED_ACADEMIC, got: %v", err)
		}
		if err := ValidateTransition(StatusSubmitted, StatusLockedAcademic, "admin_kampus", nil, ""); !errors.Is(err, ErrInvalidTransition) {
			t.Fatalf("expected ErrInvalidTransition for SUBMITTED -> LOCKED_ACADEMIC, got: %v", err)
		}
		if err := ValidateTransition(StatusLockedAcademic, StatusDraft, "dosen", nil, ""); !errors.Is(err, ErrInvalidTransition) {
			t.Fatalf("expected ErrInvalidTransition for LOCKED_ACADEMIC -> DRAFT, got: %v", err)
		}
	})

	t.Run("role enforcement on transitions", func(t *testing.T) {
		if err := ValidateTransition(StatusSubmitted, StatusApprovedProdi, "dosen", nil, ""); !errors.Is(err, ErrForbiddenRole) {
			t.Fatalf("expected ErrForbiddenRole when dosen tries APPROVED_PRODI, got: %v", err)
		}
		if err := ValidateTransition(StatusApprovedProdi, StatusLockedAcademic, "admin_prodi", nil, ""); !errors.Is(err, ErrForbiddenRole) {
			t.Fatalf("expected ErrForbiddenRole when admin_prodi tries LOCKED_ACADEMIC, got: %v", err)
		}
		if err := ValidateTransition(StatusDraft, StatusSubmitted, "mahasiswa", &score88, ""); !errors.Is(err, ErrForbiddenRole) {
			t.Fatalf("expected ErrForbiddenRole when mahasiswa tries SUBMITTED, got: %v", err)
		}
	})

	t.Run("score validation on submit and out-of-range score", func(t *testing.T) {
		if err := ValidateTransition(StatusDraft, StatusSubmitted, "dosen", nil, ""); !errors.Is(err, ErrScoreRequired) {
			t.Fatalf("expected ErrScoreRequired when submitting without score, got: %v", err)
		}
		if err := ValidateTransition(StatusDraft, StatusDraft, "dosen", &badScore, ""); !errors.Is(err, ErrInvalidScore) {
			t.Fatalf("expected ErrInvalidScore for 105, got: %v", err)
		}
	})

	t.Run("post-lock revision workflow requires reason and admin_kampus resolution", func(t *testing.T) {
		if err := ValidateTransition(StatusLockedAcademic, StatusGradeRevisionRequest, "dosen", nil, "   "); !errors.Is(err, ErrRevisionReasonRequired) {
			t.Fatalf("expected ErrRevisionReasonRequired for empty reason, got: %v", err)
		}
		if err := ValidateTransition(StatusLockedAcademic, StatusGradeRevisionRequest, "dosen", nil, "Salah input nilai UAS"); err != nil {
			t.Fatalf("LOCKED_ACADEMIC -> GRADE_REVISION_REQUEST by dosen with reason should pass, got: %v", err)
		}
		if err := ValidateTransition(StatusGradeRevisionRequest, StatusLockedAcademic, "dosen", &score75, ""); !errors.Is(err, ErrForbiddenRole) {
			t.Fatalf("expected ErrForbiddenRole when dosen tries to resolve revision, got: %v", err)
		}
		if err := ValidateTransition(StatusGradeRevisionRequest, StatusLockedAcademic, "admin_kampus", &score75, ""); err != nil {
			t.Fatalf("GRADE_REVISION_REQUEST -> LOCKED_ACADEMIC by admin_kampus should pass, got: %v", err)
		}
	})
}

func TestCanonicalTranscriptDeterministicHashAndSign(t *testing.T) {
	// Courses passed in different order must yield identical canonical JSON & SHA-256 hash.
	t1 := BuildCanonicalTranscript("kampus-a", "Universitas Nusantara", "2026101001", "Alya Putri", []CanonicalCourseGrade{
		{CourseCode: "IF201", CourseName: "Struktur Data", Credits: 3, LetterGrade: "A", GradePoint: 4.00},
		{CourseCode: "IF101", CourseName: "Algoritma & Pemrograman", Credits: 3, LetterGrade: "B+", GradePoint: 3.50},
	})
	t2 := BuildCanonicalTranscript("kampus-a", "Universitas Nusantara", "2026101001", "Alya Putri", []CanonicalCourseGrade{
		{CourseCode: "IF101", CourseName: "Algoritma & Pemrograman", Credits: 3, LetterGrade: "B+", GradePoint: 3.50},
		{CourseCode: "IF201", CourseName: "Struktur Data", Credits: 3, LetterGrade: "A", GradePoint: 4.00},
	})

	if t1.TotalCredits != 6 {
		t.Fatalf("expected total credits 6, got %d", t1.TotalCredits)
	}
	if t1.GPA != 3.75 {
		t.Fatalf("expected GPA 3.75, got %.2f", t1.GPA)
	}

	b1, err := MarshalCanonicalTranscript(t1)
	if err != nil {
		t.Fatalf("marshal t1: %v", err)
	}
	b2, err := MarshalCanonicalTranscript(t2)
	if err != nil {
		t.Fatalf("marshal t2: %v", err)
	}
	if string(b1) != string(b2) {
		t.Fatalf("canonical JSON mismatch:\n%s\nvs\n%s", string(b1), string(b2))
	}

	secret := "0123456789abcdef0123456789abcdef"
	pubB64, encPriv, err := crypto.GenerateTenantKeyPair(secret)
	if err != nil {
		t.Fatalf("generate keypair: %v", err)
	}
	priv, err := crypto.DecryptTenantPrivateKey(encPriv, secret)
	if err != nil {
		t.Fatalf("decrypt priv: %v", err)
	}

	hashHex, sigB64, err := crypto.SignCanonicalPayload(priv, b1)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	ok, err := crypto.VerifyCanonicalHash(pubB64, hashHex, sigB64)
	if err != nil || !ok {
		t.Fatalf("verify canonical hash failed: ok=%v err=%v", ok, err)
	}

	// Tampering a single grade point must change the hash and fail verification against original signature.
	tTampered := BuildCanonicalTranscript("kampus-a", "Universitas Nusantara", "2026101001", "Alya Putri", []CanonicalCourseGrade{
		{CourseCode: "IF101", CourseName: "Algoritma & Pemrograman", Credits: 3, LetterGrade: "A", GradePoint: 4.00},
		{CourseCode: "IF201", CourseName: "Struktur Data", Credits: 3, LetterGrade: "A", GradePoint: 4.00},
	})
	bTampered, _ := MarshalCanonicalTranscript(tTampered)
	tamperedHash := crypto.HashCanonicalPayload(bTampered)
	if tamperedHash == hashHex {
		t.Fatal("expected tampered hash to differ from signed hash")
	}
	okTampered, _ := crypto.VerifyCanonicalHash(pubB64, tamperedHash, sigB64)
	if okTampered {
		t.Fatal("expected tampered hash to fail Ed25519 signature verification")
	}
}
