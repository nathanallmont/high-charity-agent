package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"sync"
)

const (
	batchSize = 500
	maxKept   = 20000 // about a week of a busy mesh; the oldest go first
)

// Batch keeps its id when sent again, so High Charity never counts it twice.
type Batch struct {
	ID      string   `json:"id"`
	Packets []Packet `json:"packets"`
}

// queue holds what has not been sent, on disk only while there is something to keep.
type queue struct {
	mu      sync.Mutex
	path    string
	Current *Batch   `json:"current,omitempty"`
	Waiting []Packet `json:"waiting,omitempty"`
}

func loadQueue(path string) *queue {
	q := &queue{path: path}
	if b, err := os.ReadFile(path); err == nil {
		if json.Unmarshal(b, q) != nil {
			q.Current, q.Waiting = nil, nil
		}
	}
	return q
}

func (q *queue) add(p Packet) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.Waiting = append(q.Waiting, p)
	if extra := len(q.Waiting) - maxKept; extra > 0 {
		q.Waiting = append([]Packet{}, q.Waiting[extra:]...)
	}
}

func (q *queue) size() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	n := len(q.Waiting)
	if q.Current != nil {
		n += len(q.Current.Packets)
	}
	return n
}

// next is the batch to send: the one not yet accepted, or a new one, which may be empty.
func (q *queue) next() Batch {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.Current == nil || len(q.Current.Packets) == 0 {
		n := min(len(q.Waiting), batchSize)
		id := make([]byte, 16)
		_, _ = rand.Read(id)
		q.Current = &Batch{ID: hex.EncodeToString(id), Packets: append([]Packet{}, q.Waiting[:n]...)}
		q.Waiting = append([]Packet{}, q.Waiting[n:]...)
	}
	return *q.Current
}

func (q *queue) done() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.Current = nil
}

func (q *queue) save() error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.Waiting) == 0 && (q.Current == nil || len(q.Current.Packets) == 0) {
		if err := os.Remove(q.path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	b, err := json.Marshal(q)
	if err != nil {
		return err
	}
	return writeFile(q.path, b)
}

// writeFile replaces a file whole, readable by this user only.
func writeFile(path string, b []byte) error {
	if err := os.WriteFile(path+".new", b, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".new", path)
}
