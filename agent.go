package main

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

var keyShape = regexp.MustCompile(`^hc-[0-9a-f]{40}$`)

type settings struct {
	Key     string   `json:"key"`
	Paused  bool     `json:"paused"`
	Code    string   `json:"code,omitempty"`    // typed in, not yet accepted
	NewKey  string   `json:"newKey,omitempty"`  // what the code will be swapped for
	Address *Address `json:"address,omitempty"` // the last one the website gave
}

// State is what the window shows; the key itself is never in it.
type State struct {
	Agent      string `json:"agent"`
	Version    string `json:"version"`
	Radio      bool   `json:"radio"`
	Key        string `json:"key"`  // none, unchecked, ok or refused
	Code       string `json:"code"` // checking or refused, otherwise empty
	Name       string `json:"name"`
	Today      int    `json:"today"`
	Waiting    int    `json:"waiting"`
	LastSent   int64  `json:"lastSent"`
	Online     bool   `json:"online"`
	Paused     bool   `json:"paused"`
	Newer      string `json:"newer"`      // a later version that can be downloaded
	ClockWrong bool   `json:"clockWrong"` // nothing is kept until it is right
	Tray       bool   `json:"tray"`       // an icon by the clock keeps it running with the window away

	// Counted since the agent started, so the window can flash as each one changes.
	Heard int     `json:"heard"`
	Last  *Packet `json:"last,omitempty"`
	Sends int     `json:"sends"`
	Sent  int     `json:"sent"` // packets in the last bundle
}

type agent struct {
	dir       string
	queue     *queue
	sender    *sender
	sendEvery time.Duration
	quietSend time.Duration // with nothing heard, still say hello this often
	batchGap  time.Duration
	wake      chan struct{}

	lookupEvery time.Duration
	lookupRetry time.Duration
	joinRetry   time.Duration

	mu    sync.Mutex
	set   settings
	state State
	day   string
	asked time.Time // when the address was last asked for
	found bool      // whether that worked
}

func newAgent(dir, url string) (*agent, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	a := &agent{dir: dir, queue: loadQueue(filepath.Join(dir, "waiting.json")), sender: newSender(url),
		sendEvery: 5 * time.Minute, quietSend: 30 * time.Minute, batchGap: 15 * time.Second, wake: make(chan struct{}, 1),
		lookupEvery: 24 * time.Hour, lookupRetry: time.Hour, joinRetry: 30 * time.Second}
	if b, err := os.ReadFile(filepath.Join(dir, "settings.json")); err == nil {
		if err := json.Unmarshal(b, &a.set); err != nil {
			log.Print("settings could not be read; enter the code or key again")
		}
	}
	if a.sender.lookupURL != "" && a.set.Address != nil {
		if a.set.Address.valid() {
			a.sender.to = *a.set.Address
		} else {
			a.set.Address = nil
		}
	}
	a.state = State{Agent: "high-charity-agent", Version: version, Online: true, Key: "none", Tray: hasTray}
	if a.set.Key != "" {
		a.state.Key = "unchecked"
	}
	if a.set.Code != "" && !keyShape.MatchString(a.set.NewKey) { // left by the installer
		if !a.setCode(a.set.Code) {
			a.set.Code = ""
		}
	}
	if a.set.Code != "" {
		a.state.Code = "checking"
	}
	return a, nil
}

func (a *agent) save() error {
	b, err := json.Marshal(a.set)
	if err != nil {
		return err
	}
	return writeFile(filepath.Join(a.dir, "settings.json"), b)
}

// setKey keeps a key that looks right and has it checked at once.
func (a *agent) setKey(key string) bool {
	key = strings.ToLower(strings.TrimSpace(key))
	if !keyShape.MatchString(key) {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.set.Key, a.state.Key, a.state.Name = key, "unchecked", ""
	a.set.Code, a.set.NewKey, a.state.Code = "", "", ""
	if err := a.save(); err != nil {
		log.Print("the key could not be saved: ", err)
	}
	a.poke()
	return true
}

func (a *agent) pause(on bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.set.Paused = on
	if err := a.save(); err != nil {
		log.Print("the setting could not be saved: ", err)
	}
	if !on {
		a.poke()
	}
}

func (a *agent) poke() {
	select {
	case a.wake <- struct{}{}:
	default:
	}
}

func (a *agent) radio(connected bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.state.Radio != connected {
		log.Printf("radio connected: %t", connected)
	}
	a.state.Radio = connected
}

func (a *agent) heard(frame []byte) {
	now := time.Now()
	p, ok := readHeard(frame, now.Unix())
	if !ok {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.set.Paused || a.state.ClockWrong {
		return
	}
	a.roll(now)
	a.state.Today++
	a.state.Heard++
	a.state.Last = &p
	a.queue.add(p)
}

func (a *agent) roll(now time.Time) {
	if day := now.Format(time.DateOnly); day != a.day {
		a.day, a.state.Today = day, 0
	}
}

func (a *agent) snapshot() State {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.roll(time.Now())
	s := a.state
	s.Paused, s.Waiting = a.set.Paused, a.queue.size()
	return s
}

// send sends what is waiting; it returns true when there is more to send straight away.
func (a *agent) send(ctx context.Context) bool {
	a.mu.Lock()
	key, paused, last := a.set.Key, a.set.Paused, time.Unix(a.state.LastSent, 0)
	checked := a.state.Key == "ok" && !a.state.ClockWrong
	a.mu.Unlock()
	if key == "" || paused || (checked && a.queue.size() == 0 && time.Since(last) < a.quietSend) {
		return false
	}
	b := a.queue.next()
	r, err := a.sender.post(ctx, key, b)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.state.Online = err == nil
	if err != nil {
		if expired(err) {
			a.setClock(true)
		}
		log.Print("not sent, will try again: ", err)
		return false
	}
	if wrong, known := clockWrong(r.Date, time.Now()); known {
		a.setClock(wrong)
	}
	if a.set.Key != key { // changed while sending
		return false
	}
	switch {
	case r.OK:
		a.queue.done()
		a.state.Key, a.state.Name, a.state.LastSent = "ok", r.Name, time.Now().Unix()
		a.state.Sends++
		a.state.Sent = len(b.Packets)
		a.roll(time.Now())
		a.state.Today = max(a.state.Today, r.Today+a.queue.size())
		return a.queue.size() >= batchSize
	case r.Error == "key":
		a.state.Key = "refused"
		log.Print("High Charity did not accept the key")
	case r.Error == "bad":
		a.queue.done()
		log.Print("High Charity refused a bundle; it has been dropped")
	default:
		log.Print("High Charity asked to wait: ", r.Error)
	}
	return false
}

// run sends on a timer, and at once when the key changes; what is left is saved for next time.
func (a *agent) run(ctx context.Context) {
	wait := time.Duration(0)
	for {
		select {
		case <-ctx.Done():
			if err := a.queue.save(); err != nil {
				log.Print("what was waiting could not be saved: ", err)
			}
			return
		case <-a.wake:
		case <-time.After(wait):
		}
		a.findAddress(ctx)
		wait = a.sendEvery
		again := a.join(ctx)
		if a.send(ctx) {
			wait = a.batchGap
		}
		if again {
			wait = min(wait, a.joinRetry)
		}
		if err := a.queue.save(); err != nil {
			log.Print("what is waiting could not be saved: ", err)
		}
	}
}
