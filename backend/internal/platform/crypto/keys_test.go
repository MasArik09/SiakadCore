package crypto

import (
	"testing"
)

func TestTenantKeyPairSignAndVerifyRoundTrip(t *testing.T) {
	secret := "0123456789abcdef0123456789abcdef"
	pubB64, encPrivB64, err := GenerateTenantKeyPair(secret)
	if err != nil {
		t.Fatalf("GenerateTenantKeyPair: %v", err)
	}

	priv, err := DecryptTenantPrivateKey(encPrivB64, secret)
	if err != nil {
		t.Fatalf("DecryptTenantPrivateKey: %v", err)
	}

	payload := []byte(`{"nim":"2026101001","tenant_code":"kampus-a","gpa":3.75}`)
	hashHex, sigB64, err := SignCanonicalPayload(priv, payload)
	if err != nil {
		t.Fatalf("SignCanonicalPayload: %v", err)
	}
	if len(hashHex) != 64 {
		t.Fatalf("expected 64-char sha256 hex, got %d", len(hashHex))
	}

	ok, err := VerifyCanonicalHash(pubB64, hashHex, sigB64)
	if err != nil || !ok {
		t.Fatalf("expected valid signature, got ok=%v err=%v", ok, err)
	}

	// Tampered payload hash must fail verification.
	tamperedHash := HashCanonicalPayload([]byte(`{"nim":"2026101001","tenant_code":"kampus-a","gpa":4.00}`))
	ok, err = VerifyCanonicalHash(pubB64, tamperedHash, sigB64)
	if err != nil {
		t.Fatalf("unexpected error on tampered hash verify: %v", err)
	}
	if ok {
		t.Fatal("expected tampered hash to fail Ed25519 verification")
	}

	// Wrong encryption secret must fail decryption.
	if _, err := DecryptTenantPrivateKey(encPrivB64, "wrong-secret-key-must-fail-gcm"); err == nil {
		t.Fatal("expected decryption with wrong secret to fail")
	}

	// Another tenant's public key must fail verification.
	otherPub, _, err := GenerateTenantKeyPair(secret)
	if err != nil {
		t.Fatalf("GenerateTenantKeyPair other: %v", err)
	}
	ok, err = VerifyCanonicalHash(otherPub, hashHex, sigB64)
	if err != nil {
		t.Fatalf("unexpected error with other tenant key: %v", err)
	}
	if ok {
		t.Fatal("expected verification with another tenant public key to fail")
	}
}
