package main

import (
	"context"
	"crypto/tls"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		latest, current string
		want            bool
	}{
		{"0.1.3", "0.1.2", true}, {"v0.1.3", "0.1.2", true}, {"0.1.10", "0.1.9", true}, {"1.0.0", "0.9.9", true},
		{"0.1.2", "0.1.2", false}, {"0.1.2", "0.1.3", false}, {"0.9.9", "1.0.0", false},
		{"0.1.3", "dev", false}, {"", "0.1.2", false}, {"0.1.3-beta", "0.1.2", false}, {"<b>9.9.9", "0.1.2", false},
	} {
		if got := newer(c.latest, c.current); got != c.want {
			t.Errorf("newer(%q, %q) = %t", c.latest, c.current, got)
		}
	}
}

func TestSaysWhenAnUpdateIsOut(t *testing.T) {
	version = "0.1.3"
	t.Cleanup(func() { version = "dev" })
	to := "/releases/tag/v0.2.0"
	page := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if to == "" {
			return
		}
		w.Header().Set("Location", to)
		w.WriteHeader(http.StatusFound)
	}))
	defer page.Close()
	a := testAgent(t, t.TempDir(), "")
	a.sender.client.Transport = page.Client().Transport
	check := func(at, want string) {
		t.Helper()
		a.checkVersion(context.Background(), at)
		if got := a.snapshot().Newer; got != want {
			t.Fatalf("%q then %q: newer %q, want %q", at, to, got, want)
		}
	}
	check(page.URL, "0.2.0")
	to = ""
	check(page.URL, "0.2.0") // no answer changes nothing
	check("http://evil.example", "0.2.0")
	check("", "0.2.0")
	to = "/releases/tag/v0.1.3"
	check(page.URL, "")
}

func TestAWrongClockIsNoticedAndNothingIsKept(t *testing.T) {
	out := 2 * time.Hour
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Date", time.Now().Add(out).UTC().Format(http.TimeFormat))
		_, _ = io.WriteString(w, accepted)
	}))
	defer s.Close()
	a := testAgent(t, t.TempDir(), s.URL)
	a.setKey(testKey)
	a.send(context.Background())
	a.heard(heardFrame(0x15, 1, 0xa1, 9))
	if st := a.snapshot(); !st.ClockWrong || st.Waiting != 0 {
		t.Fatalf("clock out: %+v", st)
	}
	out = 0
	a.send(context.Background()) // asks again although nothing is waiting
	a.heard(heardFrame(0x15, 1, 0xa1, 9))
	if st := a.snapshot(); st.ClockWrong || st.Waiting != 1 {
		t.Fatalf("clock right again: %+v", st)
	}
	for _, c := range []struct {
		date         string
		wrong, known bool
	}{{"", false, false}, {"nonsense", false, false},
		{time.Now().Add(-time.Minute).UTC().Format(http.TimeFormat), false, true},
		{time.Now().Add(-time.Hour).UTC().Format(http.TimeFormat), true, true}} {
		if w, k := clockWrong(c.date, time.Now()); w != c.wrong || k != c.known {
			t.Errorf("%q: %t %t", c.date, w, k)
		}
	}
}

// With the clock years out, the secure connection itself fails.
func TestAClockYearsOutIsNoticed(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, accepted) }))
	defer s.Close()
	a := testAgent(t, t.TempDir(), s.URL)
	tr := s.Client().Transport.(*http.Transport).Clone()
	tr.TLSClientConfig = &tls.Config{RootCAs: tr.TLSClientConfig.RootCAs, Time: func() time.Time { return time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC) }}
	a.sender.client.Transport = tr
	a.setKey(testKey)
	a.send(context.Background())
	if st := a.snapshot(); st.Online || !st.ClockWrong {
		t.Fatalf("%+v", st)
	}
	a.sender.client.Transport = s.Client().Transport
	a.send(context.Background())
	if st := a.snapshot(); !st.Online || st.ClockWrong {
		t.Fatalf("clock right again: %+v", st)
	}
}
