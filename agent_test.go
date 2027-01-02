package main

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const testKey = "hc-0123456789abcdef0123456789abcdef01234567"

type call struct {
	Path    string   `json:"-"`
	Code    string   `json:"p_code"`
	Key     string   `json:"p_key"`
	Batch   string   `json:"p_batch"`
	Packets []Packet `json:"p_packets"`
}

// server stands in for High Charity, giving each answer in turn and then the last one again.
type server struct {
	*httptest.Server
	mu    sync.Mutex
	calls []call
}

func newServer(t *testing.T, answers ...string) *server {
	s := &server{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var c call
		if !strings.HasPrefix(r.URL.Path, "/rest/v1/rpc/listener_") || r.Header.Get("Content-Profile") != "high_charity" || json.NewDecoder(r.Body).Decode(&c) != nil {
			t.Errorf("unexpected request %s", r.URL)
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		c.Path = strings.TrimPrefix(r.URL.Path, "/rest/v1/rpc/")
		s.calls = append(s.calls, c)
		answer := answers[min(len(s.calls), len(answers))-1]
		if answer == "down" {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = io.WriteString(w, answer)
	}))
	t.Cleanup(s.Close)
	return s
}

func (s *server) seen() []call {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.calls)
}

func testAgent(t *testing.T, dir, url string) *agent {
	t.Helper()
	a, err := newAgent(dir, url)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

const accepted = `{"ok":true,"name":"Hilltop","today":1}`

func TestSameBundleIsSentAgainUntilAccepted(t *testing.T) {
	s, dir := newServer(t, "down", accepted), t.TempDir()
	a := testAgent(t, dir, s.URL)
	a.setKey(" " + strings.ToUpper(testKey) + "\n")
	a.heard(heardFrame(0x15, 1, 0xa1, 9))
	a.send(context.Background())
	if st := a.snapshot(); st.Online || st.Waiting != 1 || st.Today != 1 {
		t.Fatalf("after an outage: %+v", st)
	}
	if err := a.queue.save(); err != nil {
		t.Fatal(err)
	}
	b := testAgent(t, dir, s.URL) // restarted
	b.send(context.Background())
	calls := s.seen()
	if len(calls) != 2 || calls[0].Batch != calls[1].Batch || len(calls[1].Packets) != 1 || calls[1].Key != testKey {
		t.Fatalf("sent %+v", calls)
	}
	if st := b.snapshot(); st.Key != "ok" || st.Name != "Hilltop" || st.Waiting != 0 || st.Today != 1 || st.LastSent == 0 {
		t.Fatalf("after sending: %+v", st)
	}
	if err := b.queue.save(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "waiting.json")); !os.IsNotExist(err) {
		t.Fatal("nothing is waiting, but the file stayed")
	}
	b.send(context.Background())
	if len(s.seen()) != 2 {
		t.Fatal("sent with nothing to say")
	}
}

func TestAnswers(t *testing.T) {
	s := newServer(t, `{"error":"key"}`, `{"error":"slow"}`, `{"error":"bad"}`)
	a := testAgent(t, t.TempDir(), s.URL)
	a.setKey(testKey)
	a.heard(heardFrame(0x15, 1, 0xa1, 9))
	for i, want := range []struct {
		key     string
		waiting int
	}{{"refused", 1}, {"refused", 1}, {"refused", 0}} {
		a.send(context.Background())
		if st := a.snapshot(); st.Key != want.key || st.Waiting != want.waiting {
			t.Fatalf("answer %d: %+v", i, st)
		}
	}
}

func TestPauseKeepsNothingAndSendsNothing(t *testing.T) {
	s, dir := newServer(t, accepted), t.TempDir()
	a := testAgent(t, dir, s.URL)
	a.setKey(testKey)
	a.pause(true)
	a.heard(heardFrame(0x15, 1, 0xa1, 9))
	a.send(context.Background())
	if st := a.snapshot(); st.Waiting != 0 || !st.Paused || len(s.seen()) != 0 {
		t.Fatalf("paused: %+v", st)
	}
	if !testAgent(t, dir, s.URL).snapshot().Paused {
		t.Fatal("a restart forgot the pause")
	}
}

func TestQueueIsCapped(t *testing.T) {
	q := loadQueue(filepath.Join(t.TempDir(), "q"))
	for i := range maxKept + 5 {
		q.add(Packet{At: int64(i)})
	}
	if q.size() != maxKept || q.next().Packets[0].At != 5 || q.size() != maxKept {
		t.Fatal("the oldest should go first, and a bundle still counts as waiting")
	}
}

// A stand-in radio over a real connection: it only ever hears the two harmless commands.
func TestRadioToHighCharity(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	var mu sync.Mutex
	commands := map[byte]int{}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				buf := make([]byte, 256)
				for {
					n, err := c.Read(buf)
					if err != nil {
						return
					}
					mu.Lock()
					commands[buf[3]]++
					first := commands[1] == 1
					mu.Unlock()
					if n > 3 && buf[3] == 1 {
						if first {
							continue // still starting up
						}
						_, _ = c.Write([]byte{'>', 2, 0, replyHello, 1})
						f := heardFrame(0x15, 1, 0xa1, 9)
						_, _ = c.Write(append([]byte{'>', byte(len(f)), 0}, f...))
					}
				}
			}()
		}
	}()
	s := newServer(t, accepted)
	a := testAgent(t, t.TempDir(), s.URL)
	a.setKey(testKey)
	a.sendEvery = 20 * time.Millisecond
	r := newLink(l.Addr().String())
	r.helloEvery, r.quietPing, r.quietGiveUp, r.retry = 20*time.Millisecond, 50*time.Millisecond, 200*time.Millisecond, 10*time.Millisecond
	r.onState, r.onFrame = a.radio, a.heard
	ctx, stop := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); r.run(ctx) }()
	go func() { defer wg.Done(); a.run(ctx) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		sent := 0
		for _, c := range s.seen() {
			sent += len(c.Packets)
		}
		mu.Lock()
		reconnected, pinged := commands[1] >= 3, commands[22] > 0
		mu.Unlock()
		if sent >= 2 && reconnected && pinged {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("sent %d, reconnected %t, pinged %t", sent, reconnected, pinged)
		}
		time.Sleep(10 * time.Millisecond)
	}
	stop()
	wg.Wait()
	mu.Lock()
	defer mu.Unlock()
	for c := range commands {
		if c != 1 && c != 22 {
			t.Fatalf("command %d was sent to the radio", c)
		}
	}
}

func TestWindowIsForThisComputerOnly(t *testing.T) {
	const addr = "127.0.0.1:8462"
	a := testAgent(t, t.TempDir(), "http://unused")
	h := handler(a, addr, func() {})
	try := func(method, path, host, origin, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Host = host
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	home := "http://" + addr
	for _, c := range []struct {
		method, path, host, origin, body string
		want                             int
	}{
		{"GET", "/", addr, "", "", 200},
		{"GET", "/fonts/manrope.woff2", addr, "", "", 200},
		{"GET", "/state", "evil.example", "", "", 403},
		{"POST", "/key", addr, "https://evil.example", testKey, 403},
		{"POST", "/key", addr, "", testKey, 403},
		{"POST", "/key", addr, home, "nonsense", 400},
		{"POST", "/key", addr, home, testKey, 200},
		{"POST", "/pause", addr, home, "", 200},
		{"GET", "/anything", addr, "", "", 404},
	} {
		if w := try(c.method, c.path, c.host, c.origin, c.body); w.Code != c.want {
			t.Errorf("%s %s from %s %s: %d, want %d", c.method, c.path, c.host, c.origin, w.Code, c.want)
		}
	}
	w := try("GET", "/state", addr, "", "")
	if strings.Contains(w.Body.String(), testKey) || !a.snapshot().Paused {
		t.Fatalf("state: %s", w.Body)
	}
}

func TestTowerFlashesOnceForEachPacketAndBundle(t *testing.T) {
	s := newServer(t, accepted, "down", accepted)
	a := testAgent(t, t.TempDir(), s.URL)
	a.setKey(testKey)
	if st := a.snapshot(); st.Heard != 0 || st.Last != nil || st.Sends != 0 {
		t.Fatalf("before anything: %+v", st)
	}
	a.heard(heardFrame(0x15, 1, 0xa1, 9))
	a.heard([]byte{replyHello, 1}) // not a packet
	a.heard(heardFrame(0x15, 2, 0xa1, 0xb2, 9))
	a.send(context.Background())
	if st := a.snapshot(); st.Heard != 2 || st.Last == nil || st.Last.Hops != 2 || st.Sends != 1 || st.Sent != 2 {
		t.Fatalf("after two packets and a bundle: %+v", st)
	}
	a.heard(heardFrame(0x15, 1, 0xa1, 9))
	a.send(context.Background())
	if st := a.snapshot(); st.Heard != 3 || st.Sends != 1 {
		t.Fatalf("a bundle that failed is not sent: %+v", st)
	}
	a.pause(true)
	a.heard(heardFrame(0x15, 1, 0xa1, 9))
	if st := a.snapshot(); st.Heard != 3 {
		t.Fatalf("paused: %+v", st)
	}
}

func TestWindowHasTheTitleTheAgentLooksFor(t *testing.T) {
	if !strings.Contains(string(page), "<title>"+windowTitle+"</title>") {
		t.Fatal("the window's title and windowTitle differ")
	}
}
