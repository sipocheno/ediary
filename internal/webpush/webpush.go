package webpush

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// VAPIDKeys holds a P-256 ECDSA keypair encoded in URL-safe base64 (unpadded) for RFC 8292.
type VAPIDKeys struct {
	PublicKey  string `json:"public_key"`  // 65-byte uncompressed point, base64url
	PrivateKey string `json:"private_key"` // 32-byte scalar d, base64url
}

// Subscription represents a browser PushSubscription from PushManager.subscribe().
type Subscription struct {
	ID       int64  `json:"id,omitzero"`
	Endpoint string `json:"endpoint"`
	P256dh   string `json:"p256dh"` // 65-byte uncompressed client public key, base64url
	Auth     string `json:"auth"`   // 16-byte client auth secret, base64url
	Label    string `json:"label,omitempty"`
}

// Message is the JSON notification payload rendered by sw.js.
type Message struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url,omitempty"`
	Tag   string `json:"tag,omitempty"`
}

var (
	// ErrExpiredSubscription is returned when the push service responds 404 or 410 Gone.
	ErrExpiredSubscription = errors.New("push subscription expired")
)

// GenerateVAPIDKeys generates a fresh P-256 keypair for Web Push VAPID (RFC 8292).
func GenerateVAPIDKeys() (VAPIDKeys, error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return VAPIDKeys{}, err
	}
	pubBytes := elliptic.Marshal(elliptic.P256(), priv.PublicKey.X, priv.PublicKey.Y)
	dBytes := priv.D.FillBytes(make([]byte, 32))
	return VAPIDKeys{
		PublicKey:  base64.RawURLEncoding.EncodeToString(pubBytes),
		PrivateKey: base64.RawURLEncoding.EncodeToString(dBytes),
	}, nil
}

// ParseVAPIDPrivate decodes a stored VAPIDKeys pair into *ecdsa.PrivateKey.
func ParseVAPIDPrivate(keys VAPIDKeys) (*ecdsa.PrivateKey, error) {
	dBytes, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(keys.PrivateKey))
	if err != nil || len(dBytes) != 32 {
		return nil, fmt.Errorf("invalid VAPID private key")
	}
	pubBytes, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(keys.PublicKey))
	if err != nil || len(pubBytes) != 65 {
		return nil, fmt.Errorf("invalid VAPID public key")
	}
	x, y := elliptic.Unmarshal(elliptic.P256(), pubBytes)
	if x == nil || y == nil {
		return nil, fmt.Errorf("invalid VAPID P-256 public key point")
	}
	return &ecdsa.PrivateKey{
		PublicKey: ecdsa.PublicKey{Curve: elliptic.P256(), X: x, Y: y},
		D:         new(big.Int).SetBytes(dBytes),
	}, nil
}

// SignVAPIDAuth builds the Authorization: vapid t=<jwt>, k=<pub> header value for endpoint.
func SignVAPIDAuth(endpoint, subject string, keys VAPIDKeys, now time.Time) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", fmt.Errorf("invalid push endpoint URL")
	}
	priv, err := ParseVAPIDPrivate(keys)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(subject) == "" {
		subject = "mailto:ediary@localhost"
	}
	if now.IsZero() {
		now = time.Now()
	}
	aud := u.Scheme + "://" + u.Host
	headerJSON := `{"typ":"JWT","alg":"ES256"}`
	claimsBytes, err := json.Marshal(map[string]any{
		"aud": aud,
		"exp": now.Add(12 * time.Hour).Unix(),
		"sub": subject,
	})
	if err != nil {
		return "", err
	}
	signingInput := base64.RawURLEncoding.EncodeToString([]byte(headerJSON)) + "." +
		base64.RawURLEncoding.EncodeToString(claimsBytes)
	digest := sha256.Sum256([]byte(signingInput))
	r, s, err := ecdsa.Sign(rand.Reader, priv, digest[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	jwt := signingInput + "." + base64.RawURLEncoding.EncodeToString(sig)
	return fmt.Sprintf("vapid t=%s, k=%s", jwt, strings.TrimSpace(keys.PublicKey)), nil
}

// EncryptPayload encrypts plaintext per RFC 8291 (aes128gcm content encoding) using Go stdlib crypto/hkdf + crypto/ecdh.
func EncryptPayload(plaintext []byte, sub Subscription) ([]byte, error) {
	uaPubBytes, err := decodeBase64Flexible(sub.P256dh)
	if err != nil || len(uaPubBytes) != 65 {
		return nil, fmt.Errorf("invalid subscription p256dh key")
	}
	authSecret, err := decodeBase64Flexible(sub.Auth)
	if err != nil || len(authSecret) < 16 {
		return nil, fmt.Errorf("invalid subscription auth secret")
	}

	curve := ecdh.P256()
	uaPub, err := curve.NewPublicKey(uaPubBytes)
	if err != nil {
		return nil, fmt.Errorf("parse client p256dh: %w", err)
	}
	asPriv, err := curve.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	asPubBytes := asPriv.PublicKey().Bytes()

	ecdhSecret, err := asPriv.ECDH(uaPub)
	if err != nil {
		return nil, err
	}

	// RFC 8291 §3.3: IKM = HKDF-SHA256(salt=auth_secret, secret=ecdh_secret, info="WebPush: info\x00" || ua_public || as_public, L=32)
	keyInfo := make([]byte, 0, len("WebPush: info\x00")+len(uaPubBytes)+len(asPubBytes))
	keyInfo = append(keyInfo, "WebPush: info\x00"...)
	keyInfo = append(keyInfo, uaPubBytes...)
	keyInfo = append(keyInfo, asPubBytes...)
	ikm, err := hkdf.Key(sha256.New, ecdhSecret, authSecret, string(keyInfo), 32)
	if err != nil {
		return nil, err
	}

	// RFC 8188 salt (16 bytes)
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	cek, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}

	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	// Single record padded with delimiter 0x02 (last record marker per RFC 8188 §2).
	record := make([]byte, len(plaintext)+1)
	copy(record, plaintext)
	record[len(plaintext)] = 0x02
	ciphertext := gcm.Seal(nil, nonce, record, nil)

	// RFC 8188 header: salt(16) || rs(4, BE=4096) || idlen(1=65) || keyid(asPub 65) || ciphertext
	out := make([]byte, 0, 16+4+1+len(asPubBytes)+len(ciphertext))
	out = append(out, salt...)
	var rsBuf [4]byte
	binary.BigEndian.PutUint32(rsBuf[:], 4096)
	out = append(out, rsBuf[:]...)
	out = append(out, byte(len(asPubBytes)))
	out = append(out, asPubBytes...)
	out = append(out, ciphertext...)
	return out, nil
}

// ValidateEndpoint verifies that a Web Push endpoint uses HTTPS and does not target
// loopback, private, link-local, or unspecified IP addresses.
func ValidateEndpoint(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Hostname() == "" {
		return errors.New("push endpoint must be a valid https:// URL")
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || strings.HasSuffix(host, ".local") {
		return errors.New("push endpoint cannot target localhost")
	}
	if ip := net.ParseIP(host); ip != nil && isBlockedPushIP(ip) {
		return errors.New("push endpoint cannot target private or loopback addresses")
	}
	return nil
}

func isBlockedPushIP(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil && ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
		return true
	}
	return false
}

func newSafePushHTTPClient() *http.Client {
	d := &net.Dialer{Timeout: 5 * time.Second}
	tr := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, err
			}
			for _, ip := range ips {
				if isBlockedPushIP(ip.IP) {
					return nil, errors.New("blocked push endpoint IP")
				}
			}
			if len(ips) == 0 {
				return nil, errors.New("push endpoint resolved to no IPs")
			}
			return d.DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
		},
	}
	return &http.Client{
		Timeout:   10 * time.Second,
		Transport: tr,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// Send encrypts msg and sends a Web Push POST request to sub.Endpoint.
// When client is nil, strict HTTPS + non-private/loopback IP validation is enforced.
func Send(ctx context.Context, client *http.Client, sub Subscription, keys VAPIDKeys, subject string, msg Message) (int, error) {
	if client == nil {
		if err := ValidateEndpoint(sub.Endpoint); err != nil {
			return 0, err
		}
		client = newSafePushHTTPClient()
	}
	payload, err := json.Marshal(msg)
	if err != nil {
		return 0, err
	}
	body, err := EncryptPayload(payload, sub)
	if err != nil {
		return 0, err
	}
	authHeader, err := SignVAPIDAuth(sub.Endpoint, subject, keys, time.Now())
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", authHeader)
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("TTL", "86400")
	req.Header.Set("Urgency", "normal")

	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()
	if resp.StatusCode == http.StatusGone || resp.StatusCode == http.StatusNotFound {
		return resp.StatusCode, ErrExpiredSubscription
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp.StatusCode, fmt.Errorf("push service returned HTTP %d", resp.StatusCode)
	}
	return resp.StatusCode, nil
}

func decodeBase64Flexible(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	if b, err := base64.RawURLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	if b, err := base64.URLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.StdEncoding.DecodeString(s)
}
