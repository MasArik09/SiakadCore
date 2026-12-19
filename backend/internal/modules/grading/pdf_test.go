package grading

import (
	"bytes"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/siakadcore/backend/internal/platform/crypto"
)

func TestRenderTranscriptPDF(t *testing.T) {
	transcript := BuildCanonicalTranscript(
		"kampus-a",
		"Universitas Nusantara (Kampus A)",
		"2026101001",
		"Alya Putri Santoso",
		[]CanonicalCourseGrade{
			{CourseCode: "IF101", CourseName: "Algoritma & Pemrograman", Credits: 3, LetterGrade: "B+", GradePoint: 3.50},
			{CourseCode: "IF201", CourseName: "Struktur Data", Credits: 3, LetterGrade: "A", GradePoint: 4.00},
		},
	)
	canonicalBytes, err := MarshalCanonicalTranscript(transcript)
	if err != nil {
		t.Fatalf("marshal canonical: %v", err)
	}

	_, encPriv, err := crypto.GenerateTenantKeyPair("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatalf("gen keypair: %v", err)
	}
	priv, err := crypto.DecryptTenantPrivateKey(encPriv, "0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatalf("decrypt priv: %v", err)
	}
	hashHex, sigB64, err := crypto.SignCanonicalPayload(priv, canonicalBytes)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	jobID := uuid.New()
	pdfBytes, err := RenderTranscriptPDF(TranscriptPDFInput{
		JobID:        jobID,
		Transcript:   transcript,
		PayloadHash:  hashHex,
		SignatureB64: sigB64,
		VerifyURL:    "http://localhost:3000/verify/" + jobID.String() + "?sig=" + sigB64,
		IssuedAt:     time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("RenderTranscriptPDF failed: %v", err)
	}
	if !bytes.HasPrefix(pdfBytes, []byte("%PDF-")) {
		t.Fatalf("expected valid PDF header, got prefix %q", string(pdfBytes[:min(16, len(pdfBytes))]))
	}
	if len(pdfBytes) < 1500 {
		t.Fatalf("expected non-trivial PDF with embedded QR code (>1500 bytes), got %d bytes", len(pdfBytes))
	}
}
