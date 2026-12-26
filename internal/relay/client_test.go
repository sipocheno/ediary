package relay

import (
	"context"
	"net/http/httptest"
	"testing"
)

func TestClientPairPushAndPullRoundTrip(t *testing.T) {
	srv := NewServer("")
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	c := NewClient(ts.URL)
	vid, key, err := GenerateVaultCredentials()
	if err != nil {
		t.Fatalf("GenerateVaultCredentials: %v", err)
	}
	creds := VaultCredentials{VaultID: vid, SyncKeyHex: key}

	paired, err := c.CreatePairing(context.Background(), creds)
	if err != nil {
		t.Fatalf("CreatePairing: %v", err)
	}
	if len(paired.Code) != 6 {
		t.Fatalf("expected 6-digit code, got %q", paired.Code)
	}

	claimed, err := c.ClaimPairing(context.Background(), paired.Code)
	if err != nil {
		t.Fatalf("ClaimPairing: %v", err)
	}
	if claimed.VaultID != creds.VaultID || claimed.SyncKeyHex != creds.SyncKeyHex {
		t.Fatalf("claimed credentials mismatch: got %+v want %+v", claimed, creds)
	}

	if _, err := c.ClaimPairing(context.Background(), paired.Code); err == nil {
		t.Fatalf("expected second claim to fail after burn")
	}

	seq, err := c.PushDelta(context.Background(), claimed, []byte(`{"owner":"Alice"}`))
	if err != nil || seq != 1 {
		t.Fatalf("PushDelta: seq=%d err=%v", seq, err)
	}

	deltas, lastSeq, err := c.PullDeltas(context.Background(), creds, 0)
	if err != nil {
		t.Fatalf("PullDeltas: %v", err)
	}
	if lastSeq != 1 || len(deltas) != 1 || string(deltas[0]) != `{"owner":"Alice"}` {
		t.Fatalf("unexpected pull result: seq=%d deltas=%q", lastSeq, deltas)
	}
}
