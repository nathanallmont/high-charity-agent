package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"time"
)

// Address is where to send, and the public key that goes with it; the website shows both to everyone.
type Address struct {
	URL string `json:"url"`
	Key string `json:"key"`
}

// site is what the website tells every agent.
type site struct {
	Address
	Releases string `json:"releases"` // the download page
}

const lookupURL = "https://high-charity.online/agent.json"

// builtIn is used only until the first look-up works.
var builtIn = Address{"https://snzeqixvjqrgzqkkwjwz.supabase.co", "sb_publishable_m7zFZFmY4XV_VJLfhGL9fA_nNKJ_rnJ"}

var publicKeyShape = regexp.MustCompile(`^sb_publishable_[A-Za-z0-9_-]{10,200}$`)

// valid accepts only a plain https address with a public key.
func (a Address) valid() bool {
	u, err := url.Parse(a.URL)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && a.URL == "https://"+u.Host && publicKeyShape.MatchString(a.Key)
}

func (s *sender) lookup(ctx context.Context) (site, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.lookupURL, nil)
	if err != nil {
		return site{}, err
	}
	req.Header.Set("User-Agent", "high-charity-agent/"+version)
	res, err := s.client.Do(req)
	if err != nil {
		return site{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return site{}, fmt.Errorf("the website answered %d", res.StatusCode)
	}
	var to site
	if err := json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&to); err != nil {
		return site{}, err
	}
	if !to.valid() {
		return site{}, errors.New("the website gave an address that can't be used")
	}
	return to, nil
}

// findAddress asks the website where to send: at the start, once a day, and hourly while sending or asking fails.
func (a *agent) findAddress(ctx context.Context) {
	a.mu.Lock()
	wait := a.lookupEvery
	if !a.state.Online || !a.found {
		wait = a.lookupRetry
	}
	due := a.asked.IsZero() || time.Since(a.asked) >= wait
	a.mu.Unlock()
	if a.sender.lookupURL == "" || !due {
		return
	}
	got, err := a.sender.lookup(ctx)
	if err == nil {
		a.checkVersion(ctx, got.Releases)
	}
	to := got.Address
	a.mu.Lock()
	defer a.mu.Unlock()
	a.asked, a.found = time.Now(), err == nil
	if err != nil {
		log.Print("the address could not be checked, keeping the last one: ", err)
		return
	}
	if a.set.Address != nil && *a.set.Address == to {
		return
	}
	log.Print("sending to ", to.URL)
	a.sender.to, a.set.Address = to, &to
	if err := a.save(); err != nil {
		log.Print("the address could not be saved: ", err)
	}
}
