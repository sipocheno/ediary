package storage

import (
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json/v2"
	"fmt"
	"io"
	"strings"
	"time"

	"ediary/internal/domain"
)

const (
	encryptedMagic       = "EDIARYENC1"
	encSaltSize          = 16
	encNonceSize         = 12
	encKeySize           = 32 // AES-256
	encDefaultIterations = 200_000
	encMinIterations     = 10_000
	encMaxIterations     = 2_000_000
	encHeaderSize        = len(encryptedMagic) + 4 + encSaltSize + encNonceSize
)

// IsEncryptedBlob reports whether raw begins with the ediary AES-256-GCM envelope magic header.
func IsEncryptedBlob(raw []byte) bool {
	return len(raw) >= len(encryptedMagic) && string(raw[:len(encryptedMagic)]) == encryptedMagic
}

// pbkdf2SHA256 implements RFC 2898 PBKDF2-HMAC-SHA256 using only Go standard library crypto primitives.
func pbkdf2SHA256(password, salt []byte, iter, keyLen int) []byte {
	prf := func(data []byte) []byte {
		mac := hmac.New(sha256.New, password)
		_, _ = mac.Write(data)
		return mac.Sum(nil)
	}

	hashLen := sha256.Size
	numBlocks := (keyLen + hashLen - 1) / hashLen
	dk := make([]byte, 0, numBlocks*hashLen)
	var blockBuf [4]byte

	for block := 1; block <= numBlocks; block++ {
		binary.BigEndian.PutUint32(blockBuf[:], uint32(block))
		seed := make([]byte, len(salt)+4)
		copy(seed, salt)
		copy(seed[len(salt):], blockBuf[:])

		u := prf(seed)
		t := make([]byte, hashLen)
		copy(t, u)

		for i := 1; i < iter; i++ {
			u = prf(u)
			for j := range hashLen {
				t[j] ^= u[j]
			}
		}
		dk = append(dk, t...)
	}
	return dk[:keyLen]
}

// EncryptBytes encrypts plaintext with AES-256-GCM using a key derived via PBKDF2-HMAC-SHA256.
// Binary layout: magic(10) || iterations(4 BE) || salt(16) || nonce(12) || ciphertext+tag.
// The entire header is bound as GCM Additional Authenticated Data (AAD).
func EncryptBytes(plaintext []byte, passphrase string) ([]byte, error) {
	if strings.TrimSpace(passphrase) == "" {
		return nil, fmt.Errorf("passphrase cannot be empty")
	}

	salt := make([]byte, encSaltSize)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return nil, fmt.Errorf("generate salt: %w", err)
	}
	nonce := make([]byte, encNonceSize)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("generate nonce: %w", err)
	}

	key := pbkdf2SHA256([]byte(passphrase), salt, encDefaultIterations, encKeySize)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	header := make([]byte, encHeaderSize)
	copy(header, encryptedMagic)
	binary.BigEndian.PutUint32(header[len(encryptedMagic):len(encryptedMagic)+4], uint32(encDefaultIterations))
	copy(header[len(encryptedMagic)+4:len(encryptedMagic)+4+encSaltSize], salt)
	copy(header[len(encryptedMagic)+4+encSaltSize:], nonce)

	sealed := gcm.Seal(nil, nonce, plaintext, header)
	out := make([]byte, len(header)+len(sealed))
	copy(out, header)
	copy(out[len(header):], sealed)
	return out, nil
}

// DecryptBytes verifies and decrypts an ediary AES-256-GCM envelope.
func DecryptBytes(blob []byte, passphrase string) ([]byte, error) {
	if !IsEncryptedBlob(blob) || len(blob) <= encHeaderSize {
		return nil, fmt.Errorf("%w: invalid encrypted backup header", ErrDatabaseCorrupted)
	}
	if strings.TrimSpace(passphrase) == "" {
		return nil, ErrEncryptedBackup
	}

	header := blob[:encHeaderSize]
	iter := int(binary.BigEndian.Uint32(header[len(encryptedMagic) : len(encryptedMagic)+4]))
	if iter < encMinIterations || iter > encMaxIterations {
		return nil, fmt.Errorf("%w: unsupported KDF iteration count %d", ErrDatabaseCorrupted, iter)
	}
	salt := header[len(encryptedMagic)+4 : len(encryptedMagic)+4+encSaltSize]
	nonce := header[len(encryptedMagic)+4+encSaltSize : encHeaderSize]
	ciphertext := blob[encHeaderSize:]

	key := pbkdf2SHA256([]byte(passphrase), salt, iter, encKeySize)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	plaintext, err := gcm.Open(nil, nonce, ciphertext, header)
	if err != nil {
		return nil, ErrInvalidPassphrase
	}
	return plaintext, nil
}

// CompressDiaryGzip serializes a Diary to compact JSON and compresses it with gzip (used by undo_log and encrypted backups).
func CompressDiaryGzip(d *domain.Diary) ([]byte, error) {
	if d == nil {
		return nil, fmt.Errorf("diary is nil")
	}
	raw, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	gw, err := gzip.NewWriterLevel(&buf, gzip.BestSpeed)
	if err != nil {
		return nil, err
	}
	if _, err := gw.Write(raw); err != nil {
		_ = gw.Close()
		return nil, err
	}
	if err := gw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// DecompressDiaryGzip inflates a gzip-compressed diary JSON blob and normalizes it.
func DecompressDiaryGzip(blob []byte) (*domain.Diary, error) {
	gr, err := gzip.NewReader(bytes.NewReader(blob))
	if err != nil {
		return nil, fmt.Errorf("%w: invalid gzip diary blob: %v", ErrDatabaseCorrupted, err)
	}
	defer gr.Close()

	// Cap inflated snapshot at 64 MiB to guard against zip bombs.
	raw, err := io.ReadAll(io.LimitReader(gr, 64<<20))
	if err != nil {
		return nil, fmt.Errorf("%w: inflate diary blob: %v", ErrDatabaseCorrupted, err)
	}
	var d domain.Diary
	if err := json.Unmarshal(raw, &d); err != nil {
		return nil, fmt.Errorf("%w: decode diary blob: %v", ErrDatabaseCorrupted, err)
	}
	d.Normalize(time.Now())
	return &d, nil
}

// EncryptDiary compresses and encrypts d into an AES-256-GCM .ediary.enc payload.
func EncryptDiary(d *domain.Diary, passphrase string) ([]byte, error) {
	gz, err := CompressDiaryGzip(d)
	if err != nil {
		return nil, err
	}
	return EncryptBytes(gz, passphrase)
}

// DecryptDiary decrypts and inflates an AES-256-GCM .ediary.enc payload into a normalized Diary.
func DecryptDiary(blob []byte, passphrase string) (*domain.Diary, error) {
	gz, err := DecryptBytes(blob, passphrase)
	if err != nil {
		return nil, err
	}
	return DecompressDiaryGzip(gz)
}
