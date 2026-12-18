package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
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
