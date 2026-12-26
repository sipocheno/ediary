package webpush

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEncryptPayloadRoundTripRFC8291(t *testing.T) {
	curve := ecdh.P256()
	uaPriv, err := curve.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)

	sub := Subscription{
		Endpoint: "https://push.example/send/abc",
		P256dh:   base64.RawURLEncoding.EncodeToString(uaPriv.PublicKey().Bytes()),
		Auth:     base64.RawURLEncoding.EncodeToString(auth),
	}

	want := []byte(`{"title":"ediary","body":"New grade: 5"}`)
	enc, err := EncryptPayload(want, sub)
	if err != nil {
		t.Fatalf("EncryptPayload: %v", err)
	}
	if len(enc) < 21+65+17 {
		t.Fatalf("ciphertext too short: %d", len(enc))
	}

	salt := enc[:16]
	rs := binary.BigEndian.Uint32(enc[16:20])
	if rs != 4096 {
		t.Fatalf("unexpected record size %d", rs)
	}
	idLen := int(enc[20])
	if idLen != 65 {
		t.Fatalf("unexpected idLen %d", idLen)
	}
	asPubBytes := enc[21 : 21+idLen]
	ct := enc[21+idLen:]

	asPub, err := curve.NewPublicKey(asPubBytes)
	if err != nil {
		t.Fatal(err)
	}
	shared, err := uaPriv.ECDH(asPub)
	if err != nil {
		t.Fatal(err)
	}
	keyInfo := append([]byte("WebPush: info\x00"), uaPriv.PublicKey().Bytes()...)
	keyInfo = append(keyInfo, asPubBytes...)
	ikm, err := hkdf.Key(sha256.New, shared, auth, string(keyInfo), 32)
	if err != nil {
		t.Fatal(err)
	}
	cek, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	block, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(block)
	plainPadded, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		t.Fatalf("GCM open failed: %v", err)
	}
	if plainPadded[len(plainPadded)-1] != 0x02 {
		t.Fatalf("expected 0x02 delimiter, got %x", plainPadded[len(plainPadded)-1])
	}
	got := string(plainPadded[:len(plainPadded)-1])
	if got != string(want) {
		t.Fatalf("round-trip mismatch: got %q want %q", got, string(want))
	}
}

func TestGenerateAndSendVAPID(t *testing.T) {
	keys, err := GenerateVAPIDKeys()
	if err != nil {
		t.Fatal(err)
	}
	var gotAuth, gotEnc string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotEnc = r.Header.Get("Content-Encoding")
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	uaPriv, _ := ecdh.P256().GenerateKey(rand.Reader)
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)
	sub := Subscription{
		Endpoint: srv.URL + "/push/123",
		P256dh:   base64.RawURLEncoding.EncodeToString(uaPriv.PublicKey().Bytes()),
		Auth:     base64.RawURLEncoding.EncodeToString(auth),
	}
	code, err := Send(context.Background(), srv.Client(), sub, keys, "mailto:test@example.com", Message{
		Title: "ediary",
		Body:  "Test push",
	})
	if err != nil || code != http.StatusCreated {
		t.Fatalf("Send failed: code=%d err=%v", code, err)
	}
	if !strings.HasPrefix(gotAuth, "vapid t=") || !strings.Contains(gotAuth, ", k="+keys.PublicKey) {
		t.Fatalf("unexpected Authorization header: %q", gotAuth)
	}
	if gotEnc != "aes128gcm" {
		t.Fatalf("unexpected Content-Encoding: %q", gotEnc)
	}
}
