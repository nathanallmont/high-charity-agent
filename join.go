package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log"
	"regexp"
	"strings"
)

var (
	codeShape = regexp.MustCompile(`^[2-9A-HJKMNP-Z]{8}$`) // no look-alikes: never 0, 1, I, L or O
	notInCode = regexp.MustCompile(`[^0-9A-Z]`)
)

func cleanCode(s string) string { return notInCode.ReplaceAllString(strings.ToUpper(s), "") }

func makeKey() string {
	b := make([]byte, 20)
	_, _ = rand.Read(b) // never fails
	return "hc-" + hex.EncodeToString(b)
}

// enter takes whichever High Charity sent: a short code or a whole key.
func (a *agent) enter(typed string) bool {
	return a.setKey(typed) || a.setCode(typed)
}

// setCode keeps a code with the key it will be swapped for; the key in use stays until the code is accepted.
func (a *agent) setCode(typed string) bool {
	code := cleanCode(typed)
	if !codeShape.MatchString(code) {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.set.Code, a.set.NewKey, a.state.Code = code, makeKey(), "checking"
	if err := a.save(); err != nil {
		log.Print("the code could not be saved: ", err)
	}
	a.poke()
	return true
}

// join swaps a waiting code for its key; it returns true when it should be tried again soon.
func (a *agent) join(ctx context.Context) bool {
	a.mu.Lock()
	code, key := a.set.Code, a.set.NewKey
	a.mu.Unlock()
	if code == "" {
		return false
	}
	r, err := a.sender.call(ctx, "listener_join", map[string]any{"p_code": code, "p_key": key})
	a.mu.Lock()
	defer a.mu.Unlock()
	a.state.Online = err == nil
	if err != nil {
		if expired(err) {
			a.setClock(true)
		}
		log.Print("the code could not be checked, will try again: ", err)
		return true
	}
	if a.set.NewKey != key { // changed while asking
		return true
	}
	switch {
	case r.OK:
		a.set.Key, a.state.Key, a.state.Name, a.state.Code = key, "unchecked", "", ""
		log.Print("the code was accepted")
	case r.Error == "slow":
		log.Print("High Charity asked to wait before trying the code again")
		return true
	default:
		a.state.Code = "refused"
		log.Print("High Charity did not accept the code: ", r.Error)
	}
	a.set.Code, a.set.NewKey = "", ""
	if err := a.save(); err != nil {
		log.Print("the key could not be saved: ", err)
	}
	return false
}
