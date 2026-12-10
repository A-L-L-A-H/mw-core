package hooks

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"
)

const VaultCipherPrefix = "enc:xchacha20:v1:"

var errVaultLocked = errors.New("vault is locked")

// VaultSession manages in-memory symmetric key custody using Argon2id + XChaCha20-Poly1305.
type VaultSession struct {
	mu           sync.RWMutex
	key          []byte
	salt         []byte
	autoUnlocked bool
}

// NewVaultSession initializes a VaultSession and auto-unlocks when DOODLEBOOK_VAULT_KEY is set.
func NewVaultSession() *VaultSession {
	vs := &VaultSession{}
	if envKey := strings.TrimSpace(os.Getenv("DOODLEBOOK_VAULT_KEY")); envKey != "" {
		sum := sha256.Sum256([]byte("doodlebook-vault:" + envKey))
		vs.key = sum[:]
		vs.autoUnlocked = true
	}
	return vs
}

// Unlock derives an Argon2id (t=3, m=64MiB, p=4) key from passphrase into memory.
func (vs *VaultSession) Unlock(passphrase string, salt []byte) error {
	if strings.TrimSpace(passphrase) == "" {
		return errors.New("passphrase is required")
	}
	vs.mu.Lock()
	defer vs.mu.Unlock()
	if len(salt) == 0 {
		if len(vs.salt) == 0 {
			vs.salt = []byte("doodlebook-vault-default-salt")
		}
		salt = vs.salt
	} else {
		vs.salt = append([]byte(nil), salt...)
	}
	vs.key = argon2.IDKey([]byte(passphrase), salt, 3, 64*1024, 4, chacha20poly1305.KeySize)
	vs.autoUnlocked = false
	return nil
}

// Lock wipes the symmetric key from memory.
func (vs *VaultSession) Lock() {
	vs.mu.Lock()
	defer vs.mu.Unlock()
	for i := range vs.key {
		vs.key[i] = 0
	}
	vs.key = nil
	vs.autoUnlocked = false
}

// Status returns (unlocked, autoUnlocked).
func (vs *VaultSession) Status() (bool, bool) {
	vs.mu.RLock()
	defer vs.mu.RUnlock()
	return len(vs.key) == chacha20poly1305.KeySize, vs.autoUnlocked
}

// Encrypt encrypts plaintext into `enc:xchacha20:v1:<nonceHex>:<cipherHex>`.
func (vs *VaultSession) Encrypt(plaintext string) (string, error) {
	if strings.HasPrefix(plaintext, VaultCipherPrefix) {
		return plaintext, nil
	}
	vs.mu.RLock()
	keyCopy := append([]byte(nil), vs.key...)
	vs.mu.RUnlock()
	if len(keyCopy) != chacha20poly1305.KeySize {
		return "", errVaultLocked
	}
	aead, err := chacha20poly1305.NewX(keyCopy)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := aead.Seal(nil, nonce, []byte(plaintext), nil)
	return fmt.Sprintf("%s%s:%s", VaultCipherPrefix, hex.EncodeToString(nonce), hex.EncodeToString(sealed)), nil
}

// Decrypt decrypts `enc:xchacha20:v1:...` payloads or returns non-prefixed strings untouched.
func (vs *VaultSession) Decrypt(payload string) (string, error) {
	if !strings.HasPrefix(payload, VaultCipherPrefix) {
		return payload, nil
	}
	vs.mu.RLock()
	keyCopy := append([]byte(nil), vs.key...)
	vs.mu.RUnlock()
	if len(keyCopy) != chacha20poly1305.KeySize {
		return "", errVaultLocked
	}
	raw := strings.TrimPrefix(payload, VaultCipherPrefix)
	parts := strings.Split(raw, ":")
	if len(parts) != 2 {
		return "", errors.New("malformed vault ciphertext")
	}
	nonce, err := hex.DecodeString(parts[0])
	if err != nil {
		return "", err
	}
	cipherBytes, err := hex.DecodeString(parts[1])
	if err != nil {
		return "", err
	}
	aead, err := chacha20poly1305.NewX(keyCopy)
	if err != nil {
		return "", err
	}
	plain, err := aead.Open(nil, nonce, cipherBytes, nil)
	if err != nil {
		return "", errors.New("decryption failed: invalid key or corrupted ciphertext")
	}
	return string(plain), nil
}

// MaskSecret redacts secrets for safe API/log output.
func MaskSecret(secret string) string {
	if secret == "" {
		return "(none)"
	}
	if len(secret) <= 8 {
		return "***"
	}
	return secret[:4] + "..." + secret[len(secret)-4:]
}
