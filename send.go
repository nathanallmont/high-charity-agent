package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type reply struct {
	OK    bool   `json:"ok"`
	Name  string `json:"name"`
	Today int    `json:"today"`
	Error string `json:"error"`
	Date  string `json:"-"` // High Charity's own time when it answered
}

type sender struct {
	to        Address
	lookupURL string // empty when the address was given by hand
	client    *http.Client
}

// newSender starts with the built-in address, or stays with the one given by hand.
func newSender(url string) *sender {
	s := &sender{to: builtIn, lookupURL: lookupURL, client: &http.Client{
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, // never follow to another site
	}}
	if url != "" {
		s.to.URL, s.lookupURL = url, ""
	}
	return s
}

func (s *sender) post(ctx context.Context, key string, b Batch) (reply, error) {
	packets := b.Packets
	if packets == nil {
		packets = []Packet{}
	}
	return s.call(ctx, "listener_send", map[string]any{"p_key": key, "p_batch": b.ID, "p_version": version, "p_packets": packets})
}

// call asks one of High Charity's two functions for agents.
func (s *sender) call(ctx context.Context, name string, args map[string]any) (reply, error) {
	body, err := json.Marshal(args)
	if err != nil {
		return reply{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.to.URL+"/rest/v1/rpc/"+name, bytes.NewReader(body))
	if err != nil {
		return reply{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Content-Profile", "high_charity")
	req.Header.Set("apikey", s.to.Key)
	req.Header.Set("User-Agent", "high-charity-agent/"+version)
	res, err := s.client.Do(req)
	if err != nil {
		return reply{}, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if err != nil {
		return reply{}, err
	}
	if res.StatusCode != http.StatusOK {
		return reply{}, fmt.Errorf("High Charity answered %d", res.StatusCode)
	}
	r := reply{Date: res.Header.Get("Date")}
	return r, json.Unmarshal(data, &r)
}
