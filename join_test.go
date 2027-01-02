package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCodeIsSwappedForAKey(t *testing.T) {
	s, dir, ctx := newServer(t, "down", accepted), t.TempDir(), context.Background()
	a := testAgent(t, dir, s.URL)
	for _, wrong := range []string{"", "K7Q4-MP2", "K7Q4-MP2XY", "hc-123"} {
		if a.enter(wrong) {
			t.Fatalf("%q was taken", wrong)
		}
	}
	if !a.enter(" k7q4-mp2x ") || a.snapshot().Code != "checking" {
		t.Fatal("a good code was not taken")
	}
	if !a.join(ctx) || a.snapshot().Online {
		t.Fatal("an outage should be tried again")
	}
	b := testAgent(t, dir, s.URL) // restarted
	if b.snapshot().Code != "checking" || b.join(ctx) {
		t.Fatal("the code was not finished after a restart")
	}
	b.send(ctx)
	c := s.seen()
	if len(c) != 3 || c[0].Path != "listener_join" || c[0].Code != "K7Q4MP2X" || c[2].Path != "listener_send" {
		t.Fatalf("asked %+v", c)
	}
	if !keyShape.MatchString(c[0].Key) || c[0].Key != c[1].Key || c[1].Key != c[2].Key {
		t.Fatal("the same key should be used throughout, so a lost answer does no harm")
	}
	if st := b.snapshot(); st.Key != "ok" || st.Code != "" {
		t.Fatalf("after joining: %+v", st)
	}
	kept, _ := os.ReadFile(filepath.Join(dir, "settings.json"))
	if strings.Contains(string(kept), "K7Q4") || !strings.Contains(string(kept), c[0].Key) {
		t.Fatal("the key should be kept and the code forgotten")
	}
	if b.join(ctx) || len(s.seen()) != 3 {
		t.Fatal("a used code was sent again")
	}
}

func TestRefusedCodeKeepsTheKeyInUse(t *testing.T) {
	s, ctx := newServer(t, accepted, `{"error":"slow"}`, `{"error":"code"}`), context.Background()
	a := testAgent(t, t.TempDir(), s.URL)
	a.enter(testKey)
	a.send(ctx)
	a.enter("22222222")
	if !a.join(ctx) || a.snapshot().Code != "checking" {
		t.Fatal("asked to wait, so it should try again")
	}
	if a.join(ctx) || a.snapshot().Code != "refused" || a.snapshot().Key != "ok" || a.set.Key != testKey {
		t.Fatalf("after a wrong code: %+v", a.snapshot())
	}
	a.enter("22222222")
	a.enter(testKey)
	if a.snapshot().Code != "" || a.set.Code != "" {
		t.Fatal("a key pasted in should take the place of a waiting code")
	}
}

func TestCodeLeftByTheInstaller(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"key":"","code":"K7Q4MP2X","paused":false}`), 0o600); err != nil {
		t.Fatal(err)
	}
	a := testAgent(t, dir, "http://unused")
	first := a.set.NewKey
	if !keyShape.MatchString(first) || a.snapshot().Code != "checking" || testAgent(t, dir, "http://unused").set.NewKey != first {
		t.Fatal("one key should be made and kept for it")
	}
	out, _ := json.Marshal(a.snapshot())
	if strings.Contains(string(out), "K7Q4") || strings.Contains(string(out), first) {
		t.Fatal("neither the code nor the key belongs in the window's state")
	}
}
