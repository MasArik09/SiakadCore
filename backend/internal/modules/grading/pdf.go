package grading

import (
	"bytes"
	"fmt"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/google/uuid"
	qrcode "github.com/skip2/go-qrcode"
)

type TranscriptPDFInput struct {
	JobID        uuid.UUID
	Transcript   CanonicalTranscript
	PayloadHash  string
	SignatureB64 string
	VerifyURL    string
	IssuedAt     time.Time
}

// RenderTranscriptPDF generates a signed official academic transcript PDF in pure Go
// with an embedded PNG QR code pointing to the public Ed25519 verification URL.
func RenderTranscriptPDF(in TranscriptPDFInput) ([]byte, error) {
	qrPNG, err := qrcode.Encode(in.VerifyURL, qrcode.Medium, 256)
	if err != nil {
		return nil, fmt.Errorf("encode qr code: %w", err)
	}

	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(16, 16, 16)
	pdf.SetAutoPageBreak(true, 18)
	pdf.AddPage()

	// Campus accent header bar (navy for kampus-a, deep emerald for kampus-b, slate fallback).
	r, g, b := 13, 27, 54
	if strings.EqualFold(in.Transcript.TenantCode, "kampus-b") {
		r, g, b = 6, 38, 33
	}

	pdf.SetFillColor(r, g, b)
	pdf.Rect(0, 0, 210, 34, "F")

	pdf.SetTextColor(255, 255, 255)
	pdf.SetFont("Helvetica", "B", 16)
	pdf.SetXY(16, 9)
	pdf.CellFormat(135, 8, sanitizePDFText(in.Transcript.TenantName), "", 1, "L", false, 0, "")

	pdf.SetFont("Helvetica", "", 10)
	pdf.SetX(16)
	pdf.CellFormat(135, 6, "TRANSKRIP NILAI AKADEMIK RESMI (SIGNED Ed25519)", "", 1, "L", false, 0, "")

	pdf.SetFont("Helvetica", "B", 8)
	pdf.SetXY(152, 11)
	pdf.CellFormat(42, 6, "TENANT: "+strings.ToUpper(sanitizePDFText(in.Transcript.TenantCode)), "", 1, "R", false, 0, "")
	pdf.SetFont("Helvetica", "", 8)
	pdf.SetX(152)
	pdf.CellFormat(42, 5, in.IssuedAt.UTC().Format("02 Jan 2006 15:04 UTC"), "", 1, "R", false, 0, "")

	// Student Identity Summary Card
	pdf.SetY(42)
	pdf.SetDrawColor(210, 218, 230)
	pdf.SetFillColor(246, 248, 252)
	pdf.RoundedRect(16, 42, 178, 28, 3, "1234", "FD")

	pdf.SetTextColor(30, 41, 59)
	pdf.SetFont("Helvetica", "B", 9)
	pdf.SetXY(21, 46)
	pdf.CellFormat(32, 6, "Nama Mahasiswa", "", 0, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 9)
	pdf.CellFormat(70, 6, ": "+sanitizePDFText(in.Transcript.StudentName), "", 0, "L", false, 0, "")

	pdf.SetFont("Helvetica", "B", 9)
	pdf.CellFormat(28, 6, "Total SKS", "", 0, "L", false, 0, "")
	pdf.SetFont("Helvetica", "B", 10)
	pdf.CellFormat(36, 6, fmt.Sprintf(": %d SKS", in.Transcript.TotalCredits), "", 1, "L", false, 0, "")

	pdf.SetX(21)
	pdf.SetFont("Helvetica", "B", 9)
	pdf.CellFormat(32, 6, "NIM", "", 0, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 9)
	nim := in.Transcript.NIM
	if nim == "" {
		nim = "-"
	}
	pdf.CellFormat(70, 6, ": "+sanitizePDFText(nim), "", 0, "L", false, 0, "")

	pdf.SetFont("Helvetica", "B", 9)
	pdf.CellFormat(28, 6, "IPK Kumulatif", "", 0, "L", false, 0, "")
	pdf.SetFont("Helvetica", "B", 11)
	pdf.SetTextColor(r, g, b)
	pdf.CellFormat(36, 6, fmt.Sprintf(": %.2f / 4.00", in.Transcript.GPA), "", 1, "L", false, 0, "")

	pdf.SetX(21)
	pdf.SetTextColor(71, 85, 105)
	pdf.SetFont("Helvetica", "B", 8)
	pdf.CellFormat(32, 6, "ID Dokumen", "", 0, "L", false, 0, "")
	pdf.SetFont("Courier", "", 8)
	pdf.CellFormat(134, 6, ": "+in.JobID.String(), "", 1, "L", false, 0, "")

	// Courses Table
	pdf.SetY(78)
	pdf.SetFillColor(r, g, b)
	pdf.SetTextColor(255, 255, 255)
	pdf.SetFont("Helvetica", "B", 9)

	colW := []float64{12, 26, 86, 16, 18, 20}
	headers := []string{"No", "Kode MK", "Nama Mata Kuliah", "SKS", "Huruf", "Bobot"}
	aligns := []string{"C", "L", "L", "C", "C", "C"}
	for i, h := range headers {
		pdf.CellFormat(colW[i], 8, h, "1", 0, aligns[i], true, 0, "")
	}
	pdf.Ln(-1)

	pdf.SetFont("Helvetica", "", 9)
	pdf.SetTextColor(15, 23, 42)
	for idx, c := range in.Transcript.Courses {
		fill := idx%2 == 1
		if fill {
			pdf.SetFillColor(248, 250, 252)
		} else {
			pdf.SetFillColor(255, 255, 255)
		}
		pdf.SetDrawColor(226, 232, 240)
		pdf.CellFormat(colW[0], 7.5, fmt.Sprintf("%d", idx+1), "1", 0, "C", fill, 0, "")
		pdf.CellFormat(colW[1], 7.5, sanitizePDFText(c.CourseCode), "1", 0, "L", fill, 0, "")
		pdf.CellFormat(colW[2], 7.5, sanitizePDFText(truncateText(c.CourseName, 44)), "1", 0, "L", fill, 0, "")
		pdf.CellFormat(colW[3], 7.5, fmt.Sprintf("%d", c.Credits), "1", 0, "C", fill, 0, "")
		pdf.SetFont("Helvetica", "B", 9)
		pdf.CellFormat(colW[4], 7.5, sanitizePDFText(c.LetterGrade), "1", 0, "C", fill, 0, "")
		pdf.SetFont("Helvetica", "", 9)
		pdf.CellFormat(colW[5], 7.5, fmt.Sprintf("%.2f", c.GradePoint), "1", 0, "C", fill, 0, "")
		pdf.Ln(-1)
	}

	// Summary Footer Row
	pdf.SetFillColor(241, 245, 249)
	pdf.SetFont("Helvetica", "B", 9)
	pdf.CellFormat(colW[0]+colW[1]+colW[2], 8, "TOTAL SKS & INDEKS PRESTASI KUMULATIF (IPK)", "1", 0, "R", true, 0, "")
	pdf.CellFormat(colW[3], 8, fmt.Sprintf("%d", in.Transcript.TotalCredits), "1", 0, "C", true, 0, "")
	pdf.CellFormat(colW[4]+colW[5], 8, fmt.Sprintf("IPK %.2f", in.Transcript.GPA), "1", 1, "C", true, 0, "")

	// Cryptographic Verification Block + Embedded QR Code
	if pdf.GetY() > 215 {
		pdf.AddPage()
	}
	boxY := pdf.GetY() + 10
	pdf.SetDrawColor(203, 213, 225)
	pdf.SetFillColor(248, 250, 252)
	pdf.RoundedRect(16, boxY, 178, 52, 3, "1234", "FD")

	imgName := "qr-" + in.JobID.String()
	imgOpts := fpdf.ImageOptions{ImageType: "PNG", ReadDpi: true}
	pdf.RegisterImageOptionsReader(imgName, imgOpts, bytes.NewReader(qrPNG))
	pdf.ImageOptions(imgName, 21, boxY+5, 42, 42, false, imgOpts, 0, "")

	pdf.SetXY(68, boxY+6)
	pdf.SetTextColor(r, g, b)
	pdf.SetFont("Helvetica", "B", 10)
	pdf.CellFormat(120, 6, "Verifikasi Keaslian Kriptografi (Ed25519 + Live Tamper Check)", "", 1, "L", false, 0, "")

	pdf.SetX(68)
	pdf.SetTextColor(51, 65, 85)
	pdf.SetFont("Helvetica", "", 8)
	pdf.MultiCell(120, 4.2, "Pindai QR Code di samping atau buka tautan verifikasi publik untuk memeriksa validitas tanda tangan digital Ed25519 dan mencocokkan integritas nilai terkunci (LOCKED_ACADEMIC) secara langsung.", "", "L", false)

	pdf.SetXY(68, boxY+26)
	pdf.SetFont("Helvetica", "B", 7.5)
	pdf.SetTextColor(71, 85, 105)
	pdf.CellFormat(120, 4, "SHA-256 Canonical Payload Hash:", "", 1, "L", false, 0, "")
	pdf.SetX(68)
	pdf.SetFont("Courier", "", 7)
	pdf.CellFormat(120, 4, in.PayloadHash, "", 1, "L", false, 0, "")

	pdf.SetX(68)
	pdf.SetFont("Helvetica", "B", 7.5)
	pdf.CellFormat(120, 4, "Ed25519 Signature (Base64):", "", 1, "L", false, 0, "")
	pdf.SetX(68)
	pdf.SetFont("Courier", "", 6.8)
	pdf.MultiCell(120, 3.6, in.SignatureB64, "", "L", false)

	var out bytes.Buffer
	if err := pdf.Output(&out); err != nil {
		return nil, fmt.Errorf("render pdf: %w", err)
	}
	return out.Bytes(), nil
}

func truncateText(s string, maxLen int) string {
	r := []rune(s)
	if len(r) <= maxLen {
		return s
	}
	return string(r[:maxLen-3]) + "..."
}

// sanitizePDFText replaces non-Latin1 punctuation (like em-dash) so built-in Helvetica font renders cleanly.
func sanitizePDFText(s string) string {
	replacer := strings.NewReplacer(
		"—", "-",
		"–", "-",
		"’", "'",
		"‘", "'",
		"“", "\"",
		"”", "\"",
	)
	return replacer.Replace(s)
}
