package config

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
)

const (
	pinIterations = 120000
	pinSaltBytes  = 16
)

// HashPIN derives a salted iterated HMAC-SHA256 digest (PBKDF2-SHA256, pure stdlib) for local PIN lock.
// Format: "pbkdf2-sha256$<iterations>$<hex-salt>$<hex-dk>".
func HashPIN(pin string) (string, error) {
	pin = strings.TrimSpace(pin)
	if len(pin) < 4 || len(pin) > 16 {
		return "", fmt.Errorf("PIN must be 4–16 characters")
	}
	salt := make([]byte, pinSaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	dk := pbkdf2SHA256([]byte(pin), salt, pinIterations, 32)
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", pinIterations, hex.EncodeToString(salt), hex.EncodeToString(dk)), nil
}

// VerifyPIN checks pin against a stored HashPIN string in constant time.
func VerifyPIN(pin, stored string) bool {
	parts := strings.Split(stored, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false
	}
	iters, err := strconv.Atoi(parts[1])
	if err != nil || iters < 1000 || iters > 2000000 {
		return false
	}
	salt, err := hex.DecodeString(parts[2])
	if err != nil || len(salt) == 0 {
		return false
	}
	want, err := hex.DecodeString(parts[3])
	if err != nil || len(want) == 0 {
		return false
	}
	got := pbkdf2SHA256([]byte(strings.TrimSpace(pin)), salt, iters, len(want))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// GenerateRecoveryCode creates a human-friendly one-time recovery code (e.g. "AB12-CD34-EF56")
// and its salted PBKDF2 hash so users can reset a forgotten PIN without losing diary data.
func GenerateRecoveryCode() (code string, hash string, err error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "", "", err
	}
	var out strings.Builder
	for i, b := range buf {
		if i > 0 && i%4 == 0 {
			out.WriteByte('-')
		}
		out.WriteByte(alphabet[int(b)%len(alphabet)])
	}
	code = out.String()
	hash, err = HashPIN(NormalizeRecoveryCode(code))
	if err != nil {
		return "", "", err
	}
	return code, hash, nil
}

// NormalizeRecoveryCode removes dashes/spaces and uppercases a recovery code before hashing or verification.
func NormalizeRecoveryCode(code string) string {
	s := strings.ToUpper(strings.TrimSpace(code))
	s = strings.ReplaceAll(s, "-", "")
	s = strings.ReplaceAll(s, " ", "")
	return s
}

// VerifyRecoveryCode checks a user-entered recovery code against PinRecoveryHash.
func VerifyRecoveryCode(code, storedHash string) bool {
	norm := NormalizeRecoveryCode(code)
	if len(norm) < 8 || storedHash == "" {
		return false
	}
	return VerifyPIN(norm, storedHash)
}

// pbkdf2SHA256 implements RFC 2898 PBKDF2 with HMAC-SHA256 using only Go stdlib.
func pbkdf2SHA256(password, salt []byte, iter, keyLen int) []byte {
	const hLen = sha256.Size
	numBlocks := (keyLen + hLen - 1) / hLen
	dk := make([]byte, 0, numBlocks*hLen)
	var blockBuf [4]byte
	for block := 1; block <= numBlocks; block++ {
		blockBuf[0] = byte(block >> 24)
		blockBuf[1] = byte(block >> 16)
		blockBuf[2] = byte(block >> 8)
		blockBuf[3] = byte(block)

		mac := hmac.New(sha256.New, password)
		mac.Write(salt)
		mac.Write(blockBuf[:])
		u := mac.Sum(nil)
		t := make([]byte, len(u))
		copy(t, u)

		for i := 1; i < iter; i++ {
			mac.Reset()
			mac.Write(u)
			u = mac.Sum(u[:0])
			for j := range t {
				t[j] ^= u[j]
			}
		}
		dk = append(dk, t...)
	}
	return dk[:keyLen]
}
