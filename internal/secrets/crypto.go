package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

const (
	encryptedEnvelopeVersion = 1
	argon2Time               = 2
	argon2MemoryKiB          = 64 * 1024
	argon2Threads            = 2
	argon2KeyLen             = 32
	saltBytes                = 16
	nonceBytes               = 12
)

var (
	// ErrLocked indicates secrets.json is encrypted with a PIN and has not been unlocked yet.
	ErrLocked = errors.New("secrets store is locked; enter PIN to unlock")
	// ErrWrongPIN indicates decryption failed due to an incorrect PIN or corrupted ciphertext.
	ErrWrongPIN = errors.New("invalid PIN or corrupted encrypted secrets file")
)

type encryptedEnvelope struct {
	Encrypted bool   `json:"encrypted"`
	Version   int    `json:"version"`
	KDF       string `json:"kdf"`
	Time      uint32 `json:"time"`
	Memory    uint32 `json:"memory_kib"`
	Threads   uint8  `json:"threads"`
	SaltB64   string `json:"salt_b64"`
	NonceB64  string `json:"nonce_b64"`
	DataB64   string `json:"data_b64"`
}

func isEncryptedEnvelope(raw []byte) bool {
	var probe struct {
		Encrypted bool `json:"encrypted"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return false
	}
	return probe.Encrypted
}

func deriveKeyArgon2id(pin string, salt []byte, t, mem uint32, threads uint8) []byte {
	return argon2.IDKey([]byte(strings.TrimSpace(pin)), salt, t, mem, threads, argon2KeyLen)
}

func encryptSecretsPayload(data secretFileData, pin string) ([]byte, []byte, []byte, error) {
	pin = strings.TrimSpace(pin)
	if len(pin) < 4 {
		return nil, nil, nil, fmt.Errorf("PIN must be at least 4 characters")
	}
	plain, err := json.Marshal(data)
	if err != nil {
		return nil, nil, nil, err
	}
	salt := make([]byte, saltBytes)
	if _, err := rand.Read(salt); err != nil {
		return nil, nil, nil, err
	}
	key := deriveKeyArgon2id(pin, salt, argon2Time, argon2MemoryKiB, argon2Threads)
	sealed, err := sealWithKey(plain, key, salt, argon2Time, argon2MemoryKiB, argon2Threads)
	if err != nil {
		return nil, nil, nil, err
	}
	return sealed, key, salt, nil
}

func sealWithKey(plain, key, salt []byte, t, mem uint32, threads uint8) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, nonceBytes)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	ct := gcm.Seal(nil, nonce, plain, []byte("ediary-secrets-v1"))
	env := encryptedEnvelope{
		Encrypted: true,
		Version:   encryptedEnvelopeVersion,
		KDF:       "argon2id",
		Time:      t,
		Memory:    mem,
		Threads:   threads,
		SaltB64:   base64.StdEncoding.EncodeToString(salt),
		NonceB64:  base64.StdEncoding.EncodeToString(nonce),
		DataB64:   base64.StdEncoding.EncodeToString(ct),
	}
	out, err := json.Marshal(env, jsontext.WithIndent("  "))
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

func decryptSecretsPayload(raw []byte, pin string) (secretFileData, []byte, []byte, error) {
	var env encryptedEnvelope
	if err := json.Unmarshal(raw, &env); err != nil || !env.Encrypted {
		return secretFileData{}, nil, nil, ErrWrongPIN
	}
	if env.KDF != "argon2id" || env.Time == 0 || env.Time > 10 || env.Memory < 8*1024 || env.Memory > 512*1024 || env.Threads == 0 || env.Threads > 16 {
		return secretFileData{}, nil, nil, ErrWrongPIN
	}
	salt, err := base64.StdEncoding.DecodeString(env.SaltB64)
	if err != nil || len(salt) < 8 {
		return secretFileData{}, nil, nil, ErrWrongPIN
	}
	nonce, err := base64.StdEncoding.DecodeString(env.NonceB64)
	if err != nil || len(nonce) != nonceBytes {
		return secretFileData{}, nil, nil, ErrWrongPIN
	}
	ct, err := base64.StdEncoding.DecodeString(env.DataB64)
	if err != nil || len(ct) == 0 {
		return secretFileData{}, nil, nil, ErrWrongPIN
	}
	key := deriveKeyArgon2id(pin, salt, env.Time, env.Memory, env.Threads)
	block, err := aes.NewCipher(key)
	if err != nil {
		return secretFileData{}, nil, nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return secretFileData{}, nil, nil, err
	}
	plain, err := gcm.Open(nil, nonce, ct, []byte("ediary-secrets-v1"))
	if err != nil {
		return secretFileData{}, nil, nil, ErrWrongPIN
	}
	var data secretFileData
	if err := json.Unmarshal(plain, &data); err != nil {
		return secretFileData{}, nil, nil, ErrWrongPIN
	}
	return data, key, salt, nil
}
