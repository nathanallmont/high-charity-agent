package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const somePublicKey = "sb_publishable_0123456789abcdef"

func TestOnlyAPlainHTTPSAddressIsAccepted(t *testing.T) {
	if !builtIn.valid() || !(Address{"https://db.example:8443", somePublicKey}).valid() {
		t.Fatal("a good address was refused")
	}
	for _, a := range []Address{
		{}, {"", somePublicKey}, {"http://db.example", somePublicKey}, {"https://", somePublicKey},
		{"https://user@db.example", somePublicKey}, {"https://db.example/path", somePublicKey},
		{"https://db.example?x=1", somePublicKey}, {"https://db.example#x", somePublicKey},
		{"https://db.example", ""}, {"https://db.example", "sb_secret_0123456789abcdef"}, {"https://db.example", somePublicKey + "\r\nX: 1"},
	} {
		if a.valid() {
			t.Errorf("accepted %+v", a)
		}
	}
}

// moving stands in for the website and two databases, over https as in real life.
func moving(t *testing.T) (site *httptest.Server, answer *atomic.Value, oldHits, newHits *atomic.Int32, addresses [2]string) {
	answer, oldHits, newHits = &atomic.Value{}, &atomic.Int32{}, &atomic.Int32{}
	database := func(hits *atomic.Int32, wantKey string) *httptest.Server {
		s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("apikey") != wantKey {
				t.Errorf("apikey %q", r.Header.Get("apikey"))
			}
			hits.Add(1)
			_, _ = io.WriteString(w, accepted)
		}))
		t.Cleanup(s.Close)
		return s
	}
	site = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch v := answer.Load().(string); {
		case v == "down":
			w.WriteHeader(http.StatusBadGateway)
		case strings.HasPrefix(v, "https://"):
			http.Redirect(w, r, v, http.StatusFound)
		default:
			_, _ = io.WriteString(w, v)
		}
	}))
	t.Cleanup(site.Close)
	one, two := database(oldHits, somePublicKey), database(newHits, somePublicKey+"2")
	return site, answer, oldHits, newHits, [2]string{one.URL, two.URL}
}

func at(url, key string) string {
	b, _ := json.Marshal(Address{url, key})
	return string(b)
}

func lookingAt(t *testing.T, dir string, site *httptest.Server) *agent {
	a := testAgent(t, dir, "")
	a.sender.client.Transport = site.Client().Transport
	a.sender.lookupURL = site.URL
	return a
}

func TestFollowsTheWebsiteToANewAddress(t *testing.T) {
	site, answer, oldHits, newHits, db := moving(t)
	dir, ctx := t.TempDir(), context.Background()
	answer.Store(at(db[0], somePublicKey))
	a := lookingAt(t, dir, site)
	a.setKey(testKey)
	step := func(a *agent) { a.heard(heardFrame(0x15, 1, 0xa1, 9)); a.findAddress(ctx); a.send(ctx) }

	step(a)
	if oldHits.Load() != 1 {
		t.Fatal("did not send to the address the website gave")
	}
	answer.Store(at(db[1], somePublicKey+"2"))
	step(a)
	if oldHits.Load() != 2 || newHits.Load() != 0 {
		t.Fatal("asked again within a day")
	}
	a.asked = time.Now().Add(-a.lookupEvery)
	step(a)
	if newHits.Load() != 1 || a.set.Key != testKey {
		t.Fatal("did not follow the move")
	}

	// Restarted with the website down, giving nonsense or sending us elsewhere: the last good address stays.
	for i, bad := range []string{"down", "<html>", `{}`, at("http://evil.example", somePublicKey), db[0]} {
		answer.Store(bad)
		b := lookingAt(t, dir, site)
		step(b)
		if newHits.Load() != int32(2+i) || oldHits.Load() != 2 || b.found {
			t.Fatalf("%q: old %d, new %d, found %t", bad, oldHits.Load(), newHits.Load(), b.found)
		}
	}
}

func TestAsksSoonerWhenSendingFails(t *testing.T) {
	site, answer, _, newHits, db := moving(t)
	answer.Store(at("https://127.0.0.1:1", somePublicKey)) // the old database is gone
	a, ctx := lookingAt(t, t.TempDir(), site), context.Background()
	a.setKey(testKey)
	a.heard(heardFrame(0x15, 1, 0xa1, 9))
	a.findAddress(ctx)
	a.send(ctx)
	if st := a.snapshot(); st.Online || st.Waiting != 1 {
		t.Fatalf("after the old address went: %+v", st)
	}
	answer.Store(at(db[1], somePublicKey+"2"))
	a.asked = time.Now().Add(-a.lookupRetry)
	a.findAddress(ctx)
	a.send(ctx)
	if st := a.snapshot(); newHits.Load() != 1 || !st.Online || st.Waiting != 0 {
		t.Fatalf("what was waiting did not go to the new address: %+v", st)
	}
}

func TestAnAddressGivenByHandIsKept(t *testing.T) {
	a := testAgent(t, t.TempDir(), "http://127.0.0.1:9")
	a.findAddress(context.Background())
	if a.sender.to.URL != "http://127.0.0.1:9" || !a.asked.IsZero() {
		t.Fatal("asked the website anyway")
	}
}
