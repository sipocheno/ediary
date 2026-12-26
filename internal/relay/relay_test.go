package relay

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRelayZeroKnowledgeDeltaSyncAndConflict(t *testing.T) {
	srv := NewServer(t.TempDir())
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	vid, keyHex, err := GenerateVaultCredentials()
	if err != nil {
		t.Fatal(err)
	}
	key, _ := hex.DecodeString(keyHex)

	// 1. Push encrypted frame #1 from PC.
	plain1 := []byte(`{"op":"grade","subject":"Math","value_100":500}`)
	nonce1, data1, err := EncryptFrame(key, vid, 1, plain1)
	if err != nil {
		t.Fatal(err)
	}
	pushBody, _ := json.Marshal(map[string]any{"base_seq": 0, "nonce_b64": nonce1, "data_b64": data1})
	resp, err := http.Post(ts.URL+"/v1/vault/"+vid+"/push", "application/json", bytes.NewReader(pushBody))
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("push #1 failed: resp=%v err=%v", resp, err)
	}
	_ = resp.Body.Close()

	// 2. Stale base_seq from Android must return 409 Conflict (prevents silent overwrite!).
	respConflict, err := http.Post(ts.URL+"/v1/vault/"+vid+"/push", "application/json", bytes.NewReader(pushBody))
	if err != nil || respConflict.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 conflict on stale base_seq, got %v err=%v", respConflict, err)
	}
	_ = respConflict.Body.Close()

	// 3. Pull deltas on Android and decrypt cleanly.
	getResp, err := http.Get(ts.URL + "/v1/vault/" + vid + "/deltas?since=0")
	if err != nil || getResp.StatusCode != http.StatusOK {
		t.Fatalf("deltas failed: %v err=%v", getResp, err)
	}
	var deltaEnv struct {
		Deltas []DeltaFrame `json:"deltas"`
	}
	if err := json.UnmarshalRead(getResp.Body, &deltaEnv); err != nil {
		t.Fatal(err)
	}
	_ = getResp.Body.Close()
	if len(deltaEnv.Deltas) != 1 || deltaEnv.Deltas[0].Seq != 1 {
		t.Fatalf("expected 1 delta seq=1, got %+v", deltaEnv.Deltas)
	}
	gotPlain, err := DecryptFrame(key, vid, 1, deltaEnv.Deltas[0].NonceB64, deltaEnv.Deltas[0].DataB64)
	if err != nil || string(gotPlain) != string(plain1) {
		t.Fatalf("decrypt mismatch: got=%q err=%v", string(gotPlain), err)
	}

	// Ensure wrong key cannot decrypt frame.
	wrongKey := make([]byte, 32)
	_, _ = rand.Read(wrongKey)
	if _, err := DecryptFrame(wrongKey, vid, 1, deltaEnv.Deltas[0].NonceB64, deltaEnv.Deltas[0].DataB64); err == nil {
		t.Fatal("expected decryption failure with wrong key")
	}
}

func TestRelayPairingOneTimeAndBurn(t *testing.T) {
	srv := NewServer("")
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	code, err := GeneratePairingCode()
	if err != nil || len(code) != 6 {
		t.Fatalf("GeneratePairingCode: code=%q err=%v", code, err)
	}
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	saltB64 := base64.StdEncoding.EncodeToString(salt)
	pairKey := DerivePairingKey(code, salt)
	n, d, err := EncryptFrame(pairKey, "pair", 1, []byte(`{"vault_id":"abc","sync_key":"xyz"}`))
	if err != nil {
		t.Fatal(err)
	}
	env := n + ":" + d

	createBody, _ := json.Marshal(map[string]string{"code": code, "salt_b64": saltB64, "envelope": env})
	cr, err := http.Post(ts.URL+"/v1/pair/create", "application/json", bytes.NewReader(createBody))
	if err != nil || cr.StatusCode != http.StatusCreated {
		t.Fatalf("pair create failed: %v err=%v", cr, err)
	}
	_ = cr.Body.Close()

	claimBody, _ := json.Marshal(map[string]string{"code": code})
	cl, err := http.Post(ts.URL+"/v1/pair/claim", "application/json", bytes.NewReader(claimBody))
	if err != nil || cl.StatusCode != http.StatusOK {
		t.Fatalf("pair claim failed: %v err=%v", cl, err)
	}
	_ = cl.Body.Close()

	// Second claim MUST fail (one-time code burned!).
	cl2, err := http.Post(ts.URL+"/v1/pair/claim", "application/json", bytes.NewReader(claimBody))
	if err != nil || cl2.StatusCode == http.StatusOK {
		t.Fatalf("replayed pairing code must be rejected, got %v err=%v", cl2, err)
	}
	_ = cl2.Body.Close()
}
