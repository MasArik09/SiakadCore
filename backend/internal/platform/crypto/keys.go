package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
)

var (
	ErrInvalidCiphertext = errors.New("invalid encrypted key payload")
	ErrInvalidPublicKey  = errors.New("invalid ed25519 public key")
	ErrInvalidPrivateKey = errors.New("invalid ed25519 private key")
	ErrInvalidSignature  = errors.New("invalid ed25519 signature encoding")
)

// GenerateTenantKeyPair creates an Ed25519 key pair for a tenant and returns
// the base64-encoded public key plus AES-256-GCM encrypted base64 private key.
func GenerateTenantKeyPair(encryptionSecret string) (publicKeyB64 string, encryptedPrivateKeyB64 string, err error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", "", fmt.Errorf("generate ed25519 keypair: %w", err)
	}

	encPriv, err := encryptAESGCM(priv, encryptionSecret)
	if err != nil {
		return "", "", fmt.Errorf("encrypt private key: %w", err)
	}

	return base64.StdEncoding.EncodeToString(pub), encPriv, nil
}

// DecryptTenantPrivateKey decrypts a tenant's AES-256-GCM encrypted Ed25519 private key.
func DecryptTenantPrivateKey(encryptedPrivateKeyB64, encryptionSecret string) (ed25519.PrivateKey, error) {
	raw, err := decryptAESGCM(encryptedPrivateKeyB64, encryptionSecret)
	if err != nil {
		return nil, err
	}
	if len(raw) != ed25519.PrivateKeySize {
		return nil, ErrInvalidPrivateKey
	}
	return ed25519.PrivateKey(raw), nil
}

// HashCanonicalPayload returns the lowercase SHA-256 hex digest of canonical transcript bytes.
func HashCanonicalPayload(canonicalJSON []byte) string {
	sum := sha256.Sum256(canonicalJSON)
	return hex.EncodeToString(sum[:])
}

// SignCanonicalPayload hashes canonicalJSON with SHA-256 and signs the digest using Ed25519.
func SignCanonicalPayload(priv ed25519.PrivateKey, canonicalJSON []byte) (hashHex string, signatureB64 string, err error) {
	if len(priv) != ed25519.PrivateKeySize {
		return "", "", ErrInvalidPrivateKey
	}
	hashHex = HashCanonicalPayload(canonicalJSON)
	sig := ed25519.Sign(priv, []byte(hashHex))
	return hashHex, base64.StdEncoding.EncodeToString(sig), nil
}

// VerifyCanonicalHash verifies a base64 Ed25519 signature against a SHA-256 hex digest and tenant public key.
func VerifyCanonicalHash(publicKeyB64, hashHex, signatureB64 string) (bool, error) {
	pubBytes, err := base64.StdEncoding.DecodeString(publicKeyB64)
	if err != nil || len(pubBytes) != ed25519.PublicKeySize {
		return false, ErrInvalidPublicKey
	}
	sigBytes, err := base64.StdEncoding.DecodeString(signatureB64)
	if err != nil || len(sigBytes) != ed25519.SignatureSize {
		return false, ErrInvalidSignature
	}
	return ed25519.Verify(ed25519.PublicKey(pubBytes), []byte(hashHex), sigBytes), nil
}

func encryptAESGCM(plaintext []byte, secret string) (string, error) {
	key := sha256.Sum256([]byte(secret))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	ciphertext := gcm.Seal(nonce, nonce, plaintext, nil)
	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

func decryptAESGCM(encoded, secret string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, ErrInvalidCiphertext
	}
	key := sha256.Sum256([]byte(secret))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonceSize := gcm.NonceSize()
	if len(raw) < nonceSize {
		return nil, ErrInvalidCiphertext
	}
	nonce, ciphertext := raw[:nonceSize], raw[nonceSize:]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, fmt.Errorf("decrypt private key: %w", err)
	}
	return plaintext, nil
}
