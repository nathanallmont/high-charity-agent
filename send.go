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

// High Charity's public address for listeners; the key each listener pastes in is what lets data through.
const (
	defaultURL = "https://snzeqixvjqrgzqkkwjwz.supabase.co"
	publicKey  = "sb_publishable_m7zFZFmY4XV_VJLfhGL9fA_nNKJ_rnJ"
)

type reply struct {
	OK    bool   `json:"ok"`
	Name  string `json:"name"`
	Today int    `json:"today"`
	Error string `json:"error"`
}

type sender struct {
	url    string
	client *http.Client
}

func newSender(url string) *sender {
	return &sender{url: url, client: &http.Client{Timeout: 30 * time.Second}}
}

func (s *sender) post(ctx context.Context, key string, b Batch) (reply, error) {
	packets := b.Packets
	if packets == nil {
		packets = []Packet{}
	}
	body, err := json.Marshal(map[string]any{"p_key": key, "p_batch": b.ID, "p_version": version, "p_packets": packets})
	if err != nil {
		return reply{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url+"/rest/v1/rpc/listener_send", bytes.NewReader(body))
	if err != nil {
		return reply{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Content-Profile", "high_charity")
	req.Header.Set("apikey", publicKey)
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
	var r reply
	return r, json.Unmarshal(data, &r)
}
