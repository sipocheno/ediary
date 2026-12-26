package relay

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client talks to a zero-knowledge ediary-relay server using client-side AES-256-GCM.
type Client struct {
	BaseURL string
	HTTP    *http.Client
}

// VaultCredentials holds the zero-knowledge relay identity for one synced vault.
type VaultCredentials struct {
	VaultID    string `json:"vault_id"`
	SyncKeyHex string `json:"sync_key"`
}

// PairingCreated describes a live one-time 6-digit pairing slot on the relay.
type PairingCreated struct {
	Code      string `json:"code"`
	ExpiresAt string `json:"expires_at"`
}

func NewClient(baseURL string) *Client {
	return &Client{
		BaseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		HTTP: &http.Client{
			Timeout: 20 * time.Second,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{
		Timeout: 20 * time.Second,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func (c *Client) endpoint(path string) (string, error) {
	u := strings.TrimRight(strings.TrimSpace(c.BaseURL), "/")
	if u == "" || (!strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://")) {
		return "", errors.New("relay URL must start with http:// or https://")
	}
	return u + path, nil
}

// CreatePairing encrypts {vault_id, sync_key} with an Argon2id key derived from a fresh
// 6-digit code and uploads the opaque envelope to POST /v1/pair/create.
func (c *Client) CreatePairing(ctx context.Context, creds VaultCredentials) (PairingCreated, error) {
	ep, err := c.endpoint("/v1/pair/create")
	if err != nil {
		return PairingCreated{}, err
	}
	code, err := GeneratePairingCode()
	if err != nil {
		return PairingCreated{}, err
	}
	salt := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return PairingCreated{}, err
	}
	pairKey := DerivePairingKey(code, salt)
	plain, err := json.Marshal(creds)
	if err != nil {
		return PairingCreated{}, err
	}
	nonceB64, ctB64, err := EncryptFrame(pairKey, "pair", 0, plain)
	if err != nil {
		return PairingCreated{}, err
	}
	envJSON, err := json.Marshal(map[string]string{
		"nonce_b64": nonceB64,
		"data_b64":  ctB64,
	})
	if err != nil {
		return PairingCreated{}, err
	}
	body, err := json.Marshal(map[string]string{
		"code":     code,
		"salt_b64": base64.StdEncoding.EncodeToString(salt),
		"envelope": string(envJSON),
	})
	if err != nil {
		return PairingCreated{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep, bytes.NewReader(body))
	if err != nil {
		return PairingCreated{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return PairingCreated{}, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return PairingCreated{}, fmt.Errorf("relay pair/create HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var out struct {
		ExpiresAt string `json:"expires_at"`
	}
	_ = json.Unmarshal(raw, &out)
	return PairingCreated{Code: code, ExpiresAt: out.ExpiresAt}, nil
}

// ClaimPairing claims a one-time 6-digit pairing code and decrypts the vault credentials locally.
func (c *Client) ClaimPairing(ctx context.Context, code string) (VaultCredentials, error) {
	ep, err := c.endpoint("/v1/pair/claim")
	if err != nil {
		return VaultCredentials{}, err
	}
	code = strings.TrimSpace(code)
	if len(code) != 6 {
		return VaultCredentials{}, errors.New("pairing code must be 6 digits")
	}
	body, _ := json.Marshal(map[string]string{"code": code})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep, bytes.NewReader(body))
	if err != nil {
		return VaultCredentials{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return VaultCredentials{}, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return VaultCredentials{}, fmt.Errorf("relay pair/claim HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	var claimed struct {
		SaltB64  string `json:"salt_b64"`
		Envelope string `json:"envelope"`
	}
	if err := json.Unmarshal(raw, &claimed); err != nil {
		return VaultCredentials{}, err
	}
	salt, err := base64.StdEncoding.DecodeString(claimed.SaltB64)
	if err != nil || len(salt) < 8 {
		return VaultCredentials{}, errors.New("invalid salt from relay")
	}
	var env struct {
		NonceB64 string `json:"nonce_b64"`
		DataB64  string `json:"data_b64"`
	}
	if err := json.Unmarshal([]byte(claimed.Envelope), &env); err != nil {
		return VaultCredentials{}, err
	}
	pairKey := DerivePairingKey(code, salt)
	plain, err := DecryptFrame(pairKey, "pair", 0, env.NonceB64, env.DataB64)
	if err != nil {
		return VaultCredentials{}, fmt.Errorf("decrypt pairing envelope: %w", err)
	}
	var creds VaultCredentials
	if err := json.Unmarshal(plain, &creds); err != nil {
		return VaultCredentials{}, err
	}
	if creds.VaultID == "" || creds.SyncKeyHex == "" {
		return VaultCredentials{}, errors.New("incomplete vault credentials")
	}
	return creds, nil
}

// Head returns the current sequence number for vaultID on the relay.
func (c *Client) Head(ctx context.Context, vaultID string) (int64, error) {
	if !validVaultID(vaultID) {
		return 0, errors.New("invalid vault_id")
	}
	ep, err := c.endpoint("/v1/vault/" + url.PathEscape(vaultID) + "/head")
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep, nil)
	if err != nil {
		return 0, err
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, fmt.Errorf("relay head HTTP %d", resp.StatusCode)
	}
	var out struct {
		Seq int64 `json:"seq"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return 0, err
	}
	return out.Seq, nil
}

// PushDelta encrypts plaintext with AES-256-GCM and pushes it to the relay vault.
func (c *Client) PushDelta(ctx context.Context, creds VaultCredentials, plaintext []byte) (int64, error) {
	key, err := hex.DecodeString(strings.TrimSpace(creds.SyncKeyHex))
	if err != nil || len(key) != 32 {
		return 0, errors.New("sync_key must be 32-byte hex")
	}
	if !validVaultID(creds.VaultID) {
		return 0, errors.New("invalid vault_id")
	}
	ep, err := c.endpoint("/v1/vault/" + url.PathEscape(creds.VaultID) + "/push")
	if err != nil {
		return 0, err
	}
	for attempt := 0; attempt < 2; attempt++ {
		baseSeq, err := c.Head(ctx, creds.VaultID)
		if err != nil {
			return 0, err
		}
		nonceB64, dataB64, err := EncryptFrame(key, creds.VaultID, baseSeq+1, plaintext)
		if err != nil {
			return 0, err
		}
		body, _ := json.Marshal(map[string]any{
			"base_seq":  baseSeq,
			"nonce_b64": nonceB64,
			"data_b64":  dataB64,
		})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, ep, bytes.NewReader(body))
		if err != nil {
			return 0, err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := c.httpClient().Do(req)
		if err != nil {
			return 0, err
		}
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusConflict {
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return 0, fmt.Errorf("relay push HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
		}
		var out struct {
			Seq int64 `json:"seq"`
		}
		_ = json.Unmarshal(raw, &out)
		return out.Seq, nil
	}
	return 0, errors.New("relay push conflict after retry")
}

// PullDeltas fetches and decrypts all frames strictly newer than sinceSeq.
func (c *Client) PullDeltas(ctx context.Context, creds VaultCredentials, sinceSeq int64) ([][]byte, int64, error) {
	key, err := hex.DecodeString(strings.TrimSpace(creds.SyncKeyHex))
	if err != nil || len(key) != 32 {
		return nil, sinceSeq, errors.New("sync_key must be 32-byte hex")
	}
	if !validVaultID(creds.VaultID) {
		return nil, sinceSeq, errors.New("invalid vault_id")
	}
	ep, err := c.endpoint(fmt.Sprintf("/v1/vault/%s/deltas?since=%d", url.PathEscape(creds.VaultID), sinceSeq))
	if err != nil {
		return nil, sinceSeq, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep, nil)
	if err != nil {
		return nil, sinceSeq, err
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, sinceSeq, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, sinceSeq, fmt.Errorf("relay deltas HTTP %d", resp.StatusCode)
	}
	var out struct {
		Deltas []DeltaFrame `json:"deltas"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, sinceSeq, err
	}
	plaintexts := make([][]byte, 0, len(out.Deltas))
	lastSeq := sinceSeq
	for _, f := range out.Deltas {
		pt, err := DecryptFrame(key, creds.VaultID, f.Seq, f.NonceB64, f.DataB64)
		if err != nil {
			return nil, lastSeq, fmt.Errorf("decrypt delta seq=%d: %w", f.Seq, err)
		}
		plaintexts = append(plaintexts, pt)
		if f.Seq > lastSeq {
			lastSeq = f.Seq
		}
	}
	return plaintexts, lastSeq, nil
}
